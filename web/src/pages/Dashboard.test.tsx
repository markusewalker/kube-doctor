import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { BrowserRouter } from 'react-router'
import { describe, expect, it, vi } from 'vitest'

import type { ClusterInfo, HealthReport } from '@/api/types'
import { cluster, health, json } from '@/test/fixtures'

import App from '@/App'

type Responder = () => Response | Promise<Response>

/** server stubs fetch with one responder per API path; an unlisted path is a 404. */
function server(routes: Record<string, Responder>) {
  const calls: Record<string, number> = {}

  vi.stubGlobal(
    'fetch',
    vi.fn(async (path: string) => {
      calls[path] = (calls[path] ?? 0) + 1
      const responder = routes[path]

      return responder ? responder() : json({ error: 'not found' }, 404)
    }),
  )

  return calls
}

const ok = (body: HealthReport | ClusterInfo): Responder => () => json(body)

function renderDashboard() {
  // No retries and no caching between tests, so failures show up immediately.
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: 0 } } })

  return render(
    <QueryClientProvider client={client}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>,
  )
}

describe('Dashboard', () => {
  it('shows a healthy cluster', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': ok(cluster({ nodes: [], readyNodes: 3 })) })
    renderDashboard()

    expect(await screen.findByText('Healthy')).toBeInTheDocument()
    expect(screen.getByText('All health checks are passing.')).toBeInTheDocument()
    expect(screen.getByRole('meter', { name: 'Nodes' })).toHaveAttribute('aria-valuetext', 'All ready')
    expect(screen.getByRole('meter', { name: 'Deployments' })).toHaveAttribute('aria-valuetext', 'All available')
  })

  it('explains why a cluster is degraded', async () => {
    server({
      '/api/v1/health': ok(health({ status: 'Degraded', readyNodes: 2, crashLoopingPods: 2, pendingPods: 1, healthyDeployments: 3 })),
      '/api/v1/cluster': ok(cluster()),
    })
    renderDashboard()

    expect(await screen.findByText('Degraded')).toBeInTheDocument()
    expect(screen.getByText('1 node not ready · 1 pending pod · 2 crash-looping pods · 1 deployment unavailable')).toBeInTheDocument()
    expect(screen.getByRole('meter', { name: 'Nodes' })).toHaveAttribute('aria-valuetext', '2 of 3 ready')
  })

  it('lists the unavailable deployments, each linking to the topology of its namespace', async () => {
    server({
      '/api/v1/health': ok(
        health({
          healthyDeployments: 3,
          status: 'Degraded',
          totalDeployments: 4,
          unavailableDeployments: [{ availableReplicas: 1, desiredReplicas: 3, name: 'api', namespace: 'shop' }],
        }),
      ),
      '/api/v1/cluster': ok(cluster()),
    })
    renderDashboard()

    const list = await screen.findByRole('list', { name: 'Unavailable deployments' })
    const link = within(list).getByRole('link', { name: /shop\/api/ })

    expect(link).toHaveAttribute('href', expect.stringMatching(/^\/topology\?view=all&namespace=shop&select=Deployment%2Fshop%2Fapi(&context=.+)?$/))
    expect(link).toHaveTextContent('1/3 available')
  })

  it('shows the pod counts, flagging only what needs attention', async () => {
    server({ '/api/v1/health': ok(health({ pendingPods: 0, failedPods: 2, crashLoopingPods: 0, restartingPods: 4 })), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()

    await screen.findByText('Healthy')
    const pods = screen.getByRole('heading', { name: 'Pods' }).closest('section')!

    expect(within(pods).getByText(String(health().runningPods))).toBeInTheDocument()
    // Only the failed pods are flagged; zero crash-looping and zero pending carry no flag.
    expect(within(pods).getAllByText('Needs attention')).toHaveLength(1)
    expect(within(pods).queryByText('Not started')).not.toBeInTheDocument()
  })

  it('lets the grid shrink below its widest content, so a phone is not forced to scroll sideways', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()
    await screen.findByText('Healthy')

    // grid-cols-1 is minmax(0, 1fr); an implicit column would size to the nodes table's minimum width.
    expect(screen.getByRole('main')).toHaveClass('grid-cols-1')
  })

  it('shows the cluster details and nodes', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()

    expect(await screen.findByText(cluster().version)).toBeInTheDocument()
    expect(screen.getByText('https://127.0.0.1:6443')).toBeInTheDocument()
    expect(screen.getByText('K3s')).toBeInTheDocument()
    expect(screen.getByText('high confidence')).toBeInTheDocument()
    expect(screen.getByText('Self-managed / Unknown')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Nodes (3)' })).toBeInTheDocument()
  })

  it('shows the logo with its tagline as the page heading', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()

    // The heading is short for screen readers; the logo inside it keeps its fuller description.
    expect(await screen.findByRole('heading', { level: 1, name: 'KubeDoctor' })).toBeInTheDocument()
    expect(screen.getByRole('img', { name: /^KubeDoctor\b.*stethoscope/ })).toBeInTheDocument()
    expect(screen.getByText('Diagnose. Explain. Fix.')).toBeInTheDocument()
  })

  it('shows the context name and when the data was fetched', async () => {
    server({ '/api/v1/health': ok(health({ clusterName: 'prod-eu' })), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()

    expect(await screen.findByTitle('Kubernetes context')).toHaveTextContent('prod-eu')
    expect(screen.getByText(/^Updated /)).toBeInTheDocument()
  })

  it('shows loading placeholders before the data arrives', () => {
    server({ '/api/v1/health': () => new Promise<Response>(() => {}), '/api/v1/cluster': () => new Promise<Response>(() => {}) })
    renderDashboard()

    // Announced to screen readers; the visual placeholders are decorative.
    expect(screen.getAllByRole('status').map((s) => s.textContent)).toEqual(['Loading health', 'Loading cluster details'])
    expect(screen.queryByText(/^Updated /)).not.toBeInTheDocument()
  })

  it('keeps one section working when the other fails', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': () => json({ error: 'discovery timed out' }, 502) })
    renderDashboard()

    expect(await screen.findByText('Healthy')).toBeInTheDocument()

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('Could not load this section')
    expect(alert).toHaveTextContent('discovery timed out')
    expect(screen.getByRole('button', { name: 'Retry' })).toBeInTheDocument()
  })

  it('retries a failed section when asked', async () => {
    let attempts = 0
    server({
      '/api/v1/health': ok(health()),
      '/api/v1/cluster': () => (++attempts === 1 ? json({ error: 'boom' }, 502) : json(cluster())),
    })
    renderDashboard()

    await userEvent.click(await screen.findByRole('button', { name: 'Retry' }))

    expect(await screen.findByText(cluster().version)).toBeInTheDocument()
    expect(screen.queryByRole('alert')).not.toBeInTheDocument()
  })

  it('reports an unreachable server in plain language', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    renderDashboard()

    const alerts = await screen.findAllByRole('alert')
    expect(alerts).toHaveLength(2)
    expect(alerts[0]).toHaveTextContent('kubedoctor serve')
  })

  it('refetches the health, the cluster and the contexts when Refresh is pressed', async () => {
    const calls = server({
      '/api/v1/health': ok(health()),
      '/api/v1/cluster': ok(cluster()),
      '/api/v1/contexts': () => json({ contexts: [], current: '', warnings: [] }),
    })
    renderDashboard()

    await screen.findByText('Healthy')
    await screen.findByText(cluster().version)
    expect(calls).toEqual({ '/api/v1/health': 1, '/api/v1/cluster': 1, '/api/v1/contexts': 1 })

    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await waitFor(() => expect(calls).toEqual({ '/api/v1/health': 2, '/api/v1/cluster': 2, '/api/v1/contexts': 2 }))
  })

  it('switches theme from the toggle and remembers it', async () => {
    server({ '/api/v1/health': ok(health()), '/api/v1/cluster': ok(cluster()) })
    renderDashboard()
    await screen.findByText('Healthy')

    // system (light OS) -> light -> dark
    await userEvent.click(screen.getByRole('button', { name: /Theme: system/ }))
    expect(document.documentElement.dataset.theme).toBe('light')

    await userEvent.click(screen.getByRole('button', { name: /Theme: light/ }))
    expect(document.documentElement.dataset.theme).toBe('dark')
    expect(localStorage.getItem('kubedoctor-theme')).toBe('dark')
    expect(screen.getByRole('button', { name: 'Theme: dark. Switch to system.' })).toBeInTheDocument()
  })
})