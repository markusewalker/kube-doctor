import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { BrowserRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'

import type { ContextList } from '@/api/types'
import { cluster, contextList, health, json } from '@/test/fixtures'

import App from '@/App'

type Responder = () => Response | Promise<Response>

/** server stubs fetch with one responder per full request URL (query included); anything else is a 404. */
function server(routes: Record<string, Responder>) {
  const requested: string[] = []

  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string) => {
      requested.push(url)

      return routes[url]?.() ?? json({ error: 'not found' }, 404)
    }),
  )

  return requested
}

function renderDashboard() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } })

  return render(
    <QueryClientProvider client={client}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>,
  )
}

// Two clusters that can be told apart: beta (the default) has 3 nodes, alpha has 1.
const betaHealth = health({ clusterName: 'beta', totalNodes: 3, readyNodes: 3, totalPods: 30 })
const alphaHealth = health({ clusterName: 'alpha', totalNodes: 1, readyNodes: 1, totalPods: 5 })

function fleet(list: ContextList = contextList()): Record<string, Responder> {
  return {
    '/api/v1/contexts': () => json(list),
    '/api/v1/health': () => json(betaHealth),
    '/api/v1/cluster': () => json(cluster({ context: 'beta', cluster: 'cluster-beta', nodes: [] })),
    '/api/v1/health?context=alpha': () => json(alphaHealth),
    '/api/v1/cluster?context=alpha': () => json(cluster({ context: 'alpha', cluster: 'cluster-alpha', nodes: [] })),
    '/api/v1/health?context=beta': () => json(betaHealth),
    '/api/v1/cluster?context=beta': () => json(cluster({ context: 'beta', cluster: 'cluster-beta', nodes: [] })),
  }
}

const podsTotal = () => screen.getByRole('heading', { name: 'Pods' }).closest('section')!

describe('context switching', () => {
  it('keeps the selected context on the link to an unavailable deployment', async () => {
    window.history.pushState({}, '', '/?context=alpha')
    const unhealthy = { ...alphaHealth, healthyDeployments: 0, totalDeployments: 1, unavailableDeployments: [{ availableReplicas: 0, desiredReplicas: 2, name: 'api', namespace: 'shop' }] }
    server({ ...fleet(), '/api/v1/health?context=alpha': () => json(unhealthy) })
    renderDashboard()

    const link = await screen.findByRole('link', { name: /shop\/api/ })

    expect(link).toHaveAttribute('href', '/topology?view=all&namespace=shop&select=Deployment%2Fshop%2Fapi&context=alpha')
    window.history.pushState({}, '', '/')
  })

  it('offers every context, with the default selected', async () => {
    server(fleet())
    renderDashboard()

    const select = await screen.findByLabelText('Context')
    expect(select).toHaveValue('beta')
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual(['alpha', 'beta (default)'])
    expect(await screen.findByText('30')).toBeInTheDocument() // beta's pods
  })

  it("shows the other cluster's data after switching, labelled with that context", async () => {
    const requested = server(fleet())
    renderDashboard()
    await screen.findByText('30')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')

    expect(await within(podsTotal()).findByText('5')).toBeInTheDocument()
    expect(within(podsTotal()).queryByText('30')).not.toBeInTheDocument()
    expect(requested).toContain('/api/v1/health?context=alpha')
    expect(requested).toContain('/api/v1/cluster?context=alpha')
    expect(screen.getByLabelText('Context')).toHaveValue('alpha')
    expect(await screen.findByText('cluster-alpha')).toBeInTheDocument()
  })

  it('never shows the previous cluster\'s numbers while the new one loads', async () => {
    const routes = fleet()
    routes['/api/v1/health?context=alpha'] = () => new Promise<Response>(() => {}) // alpha never answers
    server(routes)
    renderDashboard()
    await screen.findByText('30')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')

    // Beta's data must not linger under alpha's name: it is replaced by a loading state.
    await waitFor(() => expect(screen.queryByText('30')).not.toBeInTheDocument())
    expect(screen.getByText('Loading health')).toBeInTheDocument()
  })

  it('keeps the selection in the address, and clears it when the default is chosen again', async () => {
    server(fleet())
    renderDashboard()
    await screen.findByText('30')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')
    expect(window.location.search).toBe('?context=alpha')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'beta')
    expect(window.location.search).toBe('')
    expect(await screen.findByText('30')).toBeInTheDocument()
  })

  it('keeps other address parameters and the path when switching', async () => {
    // An address that is not a page still has the frame around it, so the switcher works there too.
    window.history.replaceState(null, '', '/some/page?tab=2#section')
    server(fleet())
    renderDashboard()
    await screen.findByLabelText('Context')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')
    expect(window.location.pathname + window.location.search + window.location.hash).toBe('/some/page?tab=2&context=alpha#section')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'beta')
    expect(window.location.pathname + window.location.search + window.location.hash).toBe('/some/page?tab=2#section')
  })

  it('opens on the context in the address, without first querying the default', async () => {
    window.history.replaceState(null, '', '/?context=alpha')
    const requested = server(fleet())
    renderDashboard()

    await screen.findByRole('heading', { name: 'Pods' }) // wait for the first data to arrive
    expect(await within(podsTotal()).findByText('5')).toBeInTheDocument()
    expect(screen.getByLabelText('Context')).toHaveValue('alpha')
    expect(requested).not.toContain('/api/v1/health') // the default cluster was never asked about
  })

  it('falls back to the default, and cleans the address, when the saved context no longer exists', async () => {
    window.history.replaceState(null, '', '/?context=gone')
    server(fleet())
    renderDashboard()

    expect(await screen.findByText('30')).toBeInTheDocument() // beta, the default
    expect(screen.getByLabelText('Context')).toHaveValue('beta')
    expect(window.location.search).toBe('')
  })

  it('keeps using the selected context when refreshed', async () => {
    const requested = server(fleet())
    renderDashboard()
    await screen.findByText('30')
    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')
    await within(podsTotal()).findByText('5')

    const before = requested.filter((u) => u === '/api/v1/health?context=alpha').length
    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await waitFor(() => expect(requested.filter((u) => u === '/api/v1/health?context=alpha').length).toBe(before + 1))
    expect(requested.filter((u) => u === '/api/v1/health').length).toBe(1) // the default was not re-queried
  })

  it('handles context names that need encoding', async () => {
    const arn = 'arn:aws:eks:us-east-1:123456789012:cluster/prod'
    const list = contextList({
      contexts: [
        { cluster: 'c', current: true, name: 'beta', server: 'https://b.test', user: 'u' },
        { cluster: 'c', current: false, name: arn, server: 'https://a.test', user: 'u' },
      ],
    })
    const routes = fleet(list)
    routes[`/api/v1/health?context=${encodeURIComponent(arn)}`] = () => json(alphaHealth)
    routes[`/api/v1/cluster?context=${encodeURIComponent(arn)}`] = () => json(cluster())
    const requested = server(routes)
    renderDashboard()
    await screen.findByText('30')

    await userEvent.selectOptions(screen.getByLabelText('Context'), arn)

    expect(await within(podsTotal()).findByText('5')).toBeInTheDocument()
    expect(requested).toContain(`/api/v1/health?context=${encodeURIComponent(arn)}`)
    expect(new URLSearchParams(window.location.search).get('context')).toBe(arn)
  })
})

describe('without a usable context list', () => {
  it('shows just the context name when there is only one context', async () => {
    const one = contextList({ contexts: [contextList().contexts[1]!] })
    server(fleet(one))
    renderDashboard()

    expect(await screen.findByTitle('Kubernetes context')).toHaveTextContent('beta')
    expect(screen.queryByLabelText('Context')).not.toBeInTheDocument()
  })

  it('still works, showing the name, when the contexts cannot be read', async () => {
    const routes = fleet()
    routes['/api/v1/contexts'] = () => json({ error: 'cannot read kubeconfig' }, 500)
    server(routes)
    renderDashboard()

    expect(await screen.findByText('30')).toBeInTheDocument()
    expect(screen.getByTitle('Kubernetes context')).toHaveTextContent('beta')
    expect(screen.queryByLabelText('Context')).not.toBeInTheDocument()
  })
})

describe('kubeconfig warnings', () => {
  const warning = {
    contexts: ['alpha', 'beta'],
    message: 'Contexts "alpha", "beta" all use the cluster entry "default", so they connect to the same API server.',
  }

  it('explains a kubeconfig problem that affects the selected context', async () => {
    server(fleet(contextList({ warnings: [warning] })))
    renderDashboard()

    const notice = await screen.findByRole('complementary', { name: 'Kubeconfig warnings' })
    expect(notice).toHaveTextContent('Check your kubeconfig')
    expect(notice).toHaveTextContent('so they connect to the same API server')
  })

  it('follows the selected context', async () => {
    server(fleet(contextList({ warnings: [{ contexts: ['alpha'], message: 'alpha only' }] })))
    renderDashboard()
    await screen.findByText('30')

    // The default (beta) is not affected.
    expect(screen.queryByRole('complementary', { name: 'Kubeconfig warnings' })).not.toBeInTheDocument()

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')
    expect(await screen.findByRole('complementary', { name: 'Kubeconfig warnings' })).toHaveTextContent('alpha only')

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'beta')
    await waitFor(() => expect(screen.queryByRole('complementary', { name: 'Kubeconfig warnings' })).not.toBeInTheDocument())
  })

  it('stays out of the way when there is nothing to warn about', async () => {
    server(fleet())
    renderDashboard()
    await screen.findByText('30')

    expect(screen.queryByRole('complementary')).not.toBeInTheDocument()
  })
})