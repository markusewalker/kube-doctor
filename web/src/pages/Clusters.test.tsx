import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { ContextInfo } from '@/api/types'
import { cluster, contextList, json } from '@/test/fixtures'
import { currentAddress, renderApp, server } from '@/test/helpers'

const CLUSTER = '/api/v1/cluster'

// alpha is a healthy 3-node cluster; beta (the kubeconfig's default) has a node that is not ready.
const alphaInfo = cluster({ context: 'alpha', cluster: 'cluster-alpha', readyNodes: 3, totalNodes: 3, nodes: [] })
const betaInfo = cluster({ context: 'beta', cluster: 'cluster-beta', readyNodes: 2, totalNodes: 3, nodes: [] })

const routes = () => ({
  '/api/v1/contexts': () => json(contextList()),
  [`${CLUSTER}?context=alpha`]: () => json(alphaInfo),
  [`${CLUSTER}?context=beta`]: () => json(betaInfo),
})

const card = (name: string) => screen.getByRole('heading', { name }).closest('section')!
const clusterRequests = (requested: string[]) => requested.filter((url) => url.startsWith(CLUSTER))

describe('Clusters page', () => {
  it('lists every context with where it points', async () => {
    server(routes())
    renderApp('/clusters')

    expect(await screen.findByRole('heading', { name: 'alpha' })).toBeInTheDocument()

    expect(card('alpha')).toHaveTextContent('cluster-alpha')
    expect(card('alpha')).toHaveTextContent('https://alpha.test:6443')
    expect(card('alpha')).toHaveTextContent('User')
    expect(card('beta')).toHaveTextContent('https://beta.test:6443')
    expect(within(screen.getByRole('list', { name: 'Contexts' })).getAllByRole('listitem')).toHaveLength(2)
  })

  it('marks the default context and the one on screen', async () => {
    server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(within(card('beta')).getByText('default')).toBeInTheDocument()
    expect(within(card('beta')).getByText('showing')).toBeInTheDocument()
    expect(within(card('alpha')).queryByText('default')).not.toBeInTheDocument()
    expect(within(card('alpha')).queryByText('showing')).not.toBeInTheDocument()
  })

  it('shows the namespace only when a context has one', async () => {
    const withNamespace: ContextInfo = { ...contextList().contexts[0]!, namespace: 'team-a' }
    server({ ...routes(), '/api/v1/contexts': () => json(contextList({ contexts: [withNamespace, contextList().contexts[1]!] })) })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(card('alpha')).toHaveTextContent('Namespaceteam-a')
    expect(within(card('beta')).queryByText('Namespace')).not.toBeInTheDocument()
  })

  it('contacts no cluster until asked', async () => {
    const requested = server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(clusterRequests(requested)).toEqual([])
    expect(within(card('alpha')).getByText('Not checked')).toBeInTheDocument()
    expect(within(card('beta')).getByText('Not checked')).toBeInTheDocument()
  })
})

describe('checking a connection', () => {
  it('reports what the cluster runs, and checks only that one', async () => {
    const requested = server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))

    expect(await within(card('alpha')).findByText('Reachable')).toBeInTheDocument()
    expect(card('alpha')).toHaveTextContent(`${alphaInfo.version} · ${alphaInfo.distribution.name} · 3 of 3 nodes ready`)
    expect(within(card('beta')).getByText('Not checked')).toBeInTheDocument()
    expect(clusterRequests(requested)).toEqual([`${CLUSTER}?context=alpha`])
  })

  it('shows the nodes that are not ready', async () => {
    server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: beta' }))

    expect(await within(card('beta')).findByText('Reachable')).toBeInTheDocument()
    expect(card('beta')).toHaveTextContent('2 of 3 nodes ready')
  })

  it('shows a busy state while checking, and announces results politely', async () => {
    server({ ...routes(), [`${CLUSTER}?context=alpha`]: () => new Promise<Response>(() => {}) })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))

    expect(await within(card('alpha')).findByText('Checking')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Check connection: alpha' })).toBeDisabled() // no double requests
    expect(within(card('alpha')).getByText('Checking').closest('[aria-live]')).toHaveAttribute('aria-live', 'polite')
  })

  it('says a cluster is unreachable, with the reason, and lets the user try again', async () => {
    let attempts = 0
    server({
      ...routes(),
      [`${CLUSTER}?context=alpha`]: () => (++attempts === 1 ? json({ error: 'dial tcp: connection refused' }, 502) : json(alphaInfo)),
    })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))
    expect(await within(card('alpha')).findByText('Unreachable')).toBeInTheDocument()
    expect(card('alpha')).toHaveTextContent('dial tcp: connection refused')

    await userEvent.click(screen.getByRole('button', { name: 'Check again: alpha' }))

    expect(await within(card('alpha')).findByText('Reachable')).toBeInTheDocument()
    expect(within(card('alpha')).queryByText('Unreachable')).not.toBeInTheDocument()
    expect(attempts).toBe(2)
  })

  it('checks again after a success too', async () => {
    const requested = server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))
    await within(card('alpha')).findByText('Reachable')
    await userEvent.click(screen.getByRole('button', { name: 'Check again: alpha' }))

    await waitFor(() => expect(clusterRequests(requested)).toHaveLength(2))
  })

  it('does not check a context whose cluster is not defined, nor offer to use it', async () => {
    const dangling: ContextInfo = { cluster: 'gone', current: false, name: 'broken', server: '', user: 'u' }
    const requested = server({ ...routes(), '/api/v1/contexts': () => json(contextList({ contexts: [dangling, contextList().contexts[1]!] })) })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'broken' })

    expect(card('broken')).toHaveTextContent('not defined')
    expect(card('broken')).toHaveTextContent('cannot be checked or used')
    expect(screen.getByRole('button', { name: 'Check connection: broken' })).toBeDisabled()
    expect(screen.getByRole('button', { name: 'Use context: broken' })).toBeDisabled()
    expect(clusterRequests(requested)).toEqual([])
  })
})

describe('Check all', () => {
  it('checks every context, each result independent of the others', async () => {
    const requested = server({ ...routes(), [`${CLUSTER}?context=beta`]: () => json({ error: 'timed out' }, 502) })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check all' }))

    expect(await within(card('alpha')).findByText('Reachable')).toBeInTheDocument()
    expect(await within(card('beta')).findByText('Unreachable')).toBeInTheDocument()
    expect(clusterRequests(requested).sort()).toEqual([`${CLUSTER}?context=alpha`, `${CLUSTER}?context=beta`])
  })

  it('re-checks the ones already checked instead of reusing the old answer', async () => {
    const requested = server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))
    await within(card('alpha')).findByText('Reachable')
    await userEvent.click(screen.getByRole('button', { name: 'Check all' }))

    await within(card('beta')).findByText('Reachable')
    await waitFor(() => expect(clusterRequests(requested).filter((u) => u.endsWith('alpha'))).toHaveLength(2))
    expect(clusterRequests(requested).filter((u) => u.endsWith('beta'))).toHaveLength(1)
  })

  it('is unavailable when there is nothing to check', async () => {
    server({ ...routes(), '/api/v1/contexts': () => json(contextList({ contexts: [], current: '' })) })
    renderApp('/clusters')
    await screen.findByText('No contexts found.')

    expect(screen.getByRole('button', { name: 'Check all' })).toBeDisabled()
  })
})

describe('using a context', () => {
  it('shows that context on screen, and moves the "showing" marker', async () => {
    server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Use context: alpha' }))

    expect(currentAddress()).toBe('/clusters?context=alpha')
    expect(within(card('alpha')).getByText('showing')).toBeInTheDocument()
    expect(within(card('beta')).queryByText('showing')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Use context: alpha' })).not.toBeInTheDocument() // already showing
    expect(screen.getByLabelText('Context')).toHaveValue('alpha') // the header agrees
  })

  it('goes back to the default without leaving anything in the address', async () => {
    server(routes())
    renderApp('/clusters?context=alpha')
    await screen.findByRole('heading', { name: 'alpha' })

    await userEvent.click(screen.getByRole('button', { name: 'Use context: beta' }))

    expect(currentAddress()).toBe('/clusters')
    expect(within(card('beta')).getByText('showing')).toBeInTheDocument()
  })

  it('opens already showing the context in the address', async () => {
    server(routes())
    renderApp('/clusters?context=alpha')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(within(card('alpha')).getByText('showing')).toBeInTheDocument()
    expect(within(card('beta')).queryByText('showing')).not.toBeInTheDocument()
  })
})

describe('kubeconfig problems', () => {
  const problem = { contexts: ['alpha', 'beta'], message: 'alpha and beta use the same cluster entry.' }
  const withProblem = () => ({ ...routes(), '/api/v1/contexts': () => json(contextList({ warnings: [problem] })) })

  it('lists each problem once, with the contexts it affects', async () => {
    server(withProblem())
    renderApp('/clusters')

    const section = await screen.findByRole('region', { name: 'Kubeconfig problems' })
    expect(within(section).getAllByText(problem.message)).toHaveLength(1)
    expect(within(section).getByText('alpha')).toBeInTheDocument()
    expect(within(section).getByText('beta')).toBeInTheDocument()
  })

  it('marks only the affected contexts', async () => {
    const onlyAlpha = { contexts: ['alpha'], message: 'alpha is odd.' }
    server({ ...routes(), '/api/v1/contexts': () => json(contextList({ warnings: [onlyAlpha] })) })
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(card('alpha')).toHaveTextContent('Affected by a kubeconfig problem')
    expect(card('beta')).not.toHaveTextContent('Affected by a kubeconfig problem')
  })

  it('does not repeat itself in the page-wide banner here, but shows it on other pages', async () => {
    server({ ...withProblem(), '/api/v1/diagnose': () => json({ clusterName: 'beta', findings: [], rootCauses: [], summary: { critical: 0, high: 0, info: 0, low: 0, medium: 0, total: 0 } }) })

    const { unmount } = renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })
    expect(screen.queryByRole('complementary', { name: 'Kubeconfig warnings' })).not.toBeInTheDocument()
    unmount()

    renderApp('/findings')
    expect(await screen.findByRole('complementary', { name: 'Kubeconfig warnings' })).toBeInTheDocument()
  })

  it('shows no problems section for a healthy kubeconfig', async () => {
    server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(screen.queryByRole('region', { name: 'Kubeconfig problems' })).not.toBeInTheDocument()
  })
})

describe('states and the frame', () => {
  it('says so when the kubeconfig has no contexts', async () => {
    server({ ...routes(), '/api/v1/contexts': () => json(contextList({ contexts: [], current: '' })) })
    renderApp('/clusters')

    expect(await screen.findByText('No contexts found.')).toBeInTheDocument()
    expect(screen.getByText(/--kubeconfig/)).toBeInTheDocument()
  })

  it('shows a loading state', () => {
    server({ '/api/v1/contexts': () => new Promise<Response>(() => {}) })
    renderApp('/clusters')

    expect(screen.getByText('Loading contexts')).toBeInTheDocument()
  })

  it('reports a failure to read the contexts, and retries', async () => {
    let attempts = 0
    server({ ...routes(), '/api/v1/contexts': () => (++attempts === 1 ? json({ error: 'cannot read kubeconfig' }, 500) : json(contextList())) })
    renderApp('/clusters')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('cannot read kubeconfig')

    await userEvent.click(within(alert).getByRole('button', { name: 'Retry' }))
    expect(await screen.findByRole('heading', { name: 'alpha' })).toBeInTheDocument()
  })

  it('is a tab in the navigation, marked when open', async () => {
    server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })

    expect(within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', { name: 'Clusters' })).toHaveAttribute('aria-current', 'page')
  })

  it('refreshes only the connections that were checked', async () => {
    const requested = server(routes())
    renderApp('/clusters')
    await screen.findByRole('heading', { name: 'alpha' })
    await userEvent.click(screen.getByRole('button', { name: 'Check connection: alpha' }))
    await within(card('alpha')).findByText('Reachable')

    await userEvent.click(screen.getByRole('button', { name: 'Refresh' }))

    await waitFor(() => expect(clusterRequests(requested)).toHaveLength(2))
    expect(clusterRequests(requested).every((u) => u.endsWith('alpha'))).toBe(true) // beta was never asked about
  })
})