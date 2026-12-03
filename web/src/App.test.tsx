import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { cluster, contextList, health, json, report } from '@/test/fixtures'
import { currentAddress, renderApp, server } from '@/test/helpers'

const routes = () => ({
  '/api/v1/contexts': () => json(contextList()),
  '/api/v1/health': () => json(health({ clusterName: 'beta' })),
  '/api/v1/cluster': () => json(cluster({ nodes: [] })),
  '/api/v1/diagnose': () => json(report()),
})

const nav = () => screen.getByRole('navigation', { name: 'Main' })

describe('navigation', () => {
  it('has a tab for each page, with the current page marked', async () => {
    server(routes())
    renderApp('/')

    expect(within(nav()).getAllByRole('link').map((a) => a.textContent)).toEqual(['Dashboard', 'Findings', 'Topology', 'Reports', 'Clusters'])
    expect(within(nav()).getByRole('link', { name: 'Dashboard' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav()).getByRole('link', { name: 'Findings' })).not.toHaveAttribute('aria-current')
    expect(await screen.findByText('Healthy')).toBeInTheDocument()
  })

  it('opens the dashboard at "/" and the findings at "/findings"', async () => {
    server(routes())
    const { unmount } = renderApp('/')
    expect(await screen.findByText('Overall status')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Findings' })).not.toBeInTheDocument()
    unmount()

    renderApp('/findings')
    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(within(nav()).getByRole('link', { name: 'Findings' })).toHaveAttribute('aria-current', 'page')
    expect(within(nav()).getByRole('link', { name: 'Dashboard' })).not.toHaveAttribute('aria-current')
  })

  it('switches page when a tab is clicked, without reloading', async () => {
    const requested = server(routes())
    renderApp('/')
    await screen.findByText('Healthy')

    await userEvent.click(within(nav()).getByRole('link', { name: 'Findings' }))

    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(currentAddress()).toBe('/findings')
    expect(within(nav()).getByRole('link', { name: 'Findings' })).toHaveAttribute('aria-current', 'page')
    expect(requested.filter((u) => u === '/api/v1/contexts')).toHaveLength(1) // the frame was not rebuilt
  })

  it('only runs the heavy diagnosis when the Findings page is opened', async () => {
    const requested = server(routes())
    renderApp('/')
    await screen.findByText('Healthy')

    expect(requested).not.toContain('/api/v1/diagnose')

    await userEvent.click(within(nav()).getByRole('link', { name: 'Findings' }))
    await screen.findByText('3 findings')
    expect(requested).toContain('/api/v1/diagnose')
  })

  it('keeps the selected context when changing tab, in both directions', async () => {
    const requested = server({
      ...routes(),
      '/api/v1/health?context=alpha': () => json(health({ clusterName: 'alpha' })),
      '/api/v1/cluster?context=alpha': () => json(cluster({ nodes: [] })),
      '/api/v1/diagnose?context=alpha': () => json(report()),
    })
    renderApp('/?context=alpha')
    await screen.findByText('Healthy')

    expect(within(nav()).getByRole('link', { name: 'Findings' })).toHaveAttribute('href', '/findings?context=alpha')

    await userEvent.click(within(nav()).getByRole('link', { name: 'Findings' }))
    await screen.findByText('3 findings')
    expect(currentAddress()).toBe('/findings?context=alpha')
    expect(requested).toContain('/api/v1/diagnose?context=alpha')
    expect(screen.getByLabelText('Context')).toHaveValue('alpha')

    await userEvent.click(within(nav()).getByRole('link', { name: 'Dashboard' }))
    expect(await screen.findByText('Overall status')).toBeInTheDocument()
    expect(currentAddress()).toBe('/?context=alpha')
  })

  it("does not carry one page's filters to the other page", async () => {
    server({ ...routes(), '/api/v1/diagnose?context=alpha&namespace=shop&minSeverity=high': () => json(report()) })
    renderApp('/findings?context=alpha&minSeverity=high&namespace=shop')
    await screen.findByText('3 findings')

    const dashboard = within(nav()).getByRole('link', { name: 'Dashboard' })
    expect(dashboard).toHaveAttribute('href', '/?context=alpha') // the context, and nothing else

    await userEvent.click(dashboard)
    expect(currentAddress()).toBe('/?context=alpha')
  })

  it('links without a context parameter when the default is in use', async () => {
    server(routes())
    renderApp('/findings')
    await screen.findByText('3 findings')

    expect(within(nav()).getByRole('link', { name: 'Dashboard' })).toHaveAttribute('href', '/')
    expect(within(nav()).getByRole('link', { name: 'Findings' })).toHaveAttribute('href', '/findings')
  })
})

describe('the frame around every page', () => {
  it('shows the logo, the refresh button, the theme toggle and the context switcher on both pages', async () => {
    server(routes())

    for (const address of ['/', '/findings']) {
      const { unmount } = renderApp(address)
      await screen.findByLabelText('Context')

      expect(screen.getByRole('heading', { level: 1, name: 'KubeDoctor' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: 'Refresh' })).toBeInTheDocument()
      expect(screen.getByRole('button', { name: /Theme:/ })).toBeInTheDocument()
      unmount()
    }
  })

  it('refreshes what is on screen: the findings on the Findings page, not the dashboard', async () => {
    const requested = server(routes())
    renderApp('/findings')
    await screen.findByText('3 findings')

    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await waitFor(() => expect(requested.filter((u) => u === '/api/v1/diagnose')).toHaveLength(2))
    expect(requested).not.toContain('/api/v1/health')
    expect(requested).not.toContain('/api/v1/cluster')
  })

  it('cleans up a context that no longer exists on any page, keeping the other parameters', async () => {
    server({ ...routes(), '/api/v1/diagnose?minSeverity=high': () => json(report()) })
    renderApp('/findings?context=gone&minSeverity=high')

    await waitFor(() => expect(currentAddress()).toBe('/findings?minSeverity=high'))
    expect(await screen.findByText('3 findings')).toBeInTheDocument()
    expect(screen.getByLabelText('Context')).toHaveValue('beta')
  })

  it('shows kubeconfig warnings above whichever page is open', async () => {
    const warning = { contexts: ['beta'], message: 'beta and alpha are the same cluster' }
    server({ ...routes(), '/api/v1/contexts': () => json(contextList({ warnings: [warning] })) })
    renderApp('/findings')

    expect(await screen.findByRole('complementary', { name: 'Kubeconfig warnings' })).toHaveTextContent('beta and alpha are the same cluster')
    expect(await screen.findByText('3 findings')).toBeInTheDocument()
  })
})

describe('an address that is not a page', () => {
  it('says so, inside the frame, and links back keeping the context', async () => {
    server({
      ...routes(),
      '/api/v1/health?context=alpha': () => json(health({ clusterName: 'alpha' })),
      '/api/v1/cluster?context=alpha': () => json(cluster({ nodes: [] })),
    })
    renderApp('/nowhere?context=alpha')

    expect(await screen.findByRole('heading', { name: 'Page not found' })).toBeInTheDocument()
    expect(screen.getByRole('navigation', { name: 'Main' })).toBeInTheDocument()

    const back = screen.getByRole('link', { name: 'Back to the dashboard' })
    expect(back).toHaveAttribute('href', '/?context=alpha')

    await userEvent.click(back)
    expect(await screen.findByText('Healthy')).toBeInTheDocument()
  })

  it('marks neither tab as current', async () => {
    server(routes())
    renderApp('/nowhere')
    await screen.findByRole('heading', { name: 'Page not found' })

    expect(within(nav()).queryByRole('link', { current: 'page' })).not.toBeInTheDocument()
  })
})