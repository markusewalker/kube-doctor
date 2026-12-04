import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { contextList, json, topology } from '@/test/fixtures'
import { currentAddress, renderApp, server } from '@/test/helpers'

const TOPOLOGY = '/api/v1/topology'

const none = topology({ edges: [], nodes: [] })

describe('Topology page', () => {
  it('summarises the resources and how many need attention', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')

    expect(await screen.findByText('6 resources, 3 needing attention')).toBeInTheDocument()
  })

  it('says when nothing needs attention, and pluralises', async () => {
    const calm = topology({ edges: [], nodes: [{ detail: 'Running', findings: [], id: 'Pod/x/p', kind: 'Pod', name: 'p', namespace: 'x', status: 'healthy' }] })
    server({ [TOPOLOGY]: () => json(calm) })
    renderApp('/topology')

    expect(await screen.findByText('1 resource, none needing attention')).toBeInTheDocument()
  })

  it('draws the graph by default, loading the graph library only then', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')

    expect(await screen.findByRole('group', { name: 'Resource graph' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Graph' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('shows every resource as a card in the graph', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')

    const graph = await screen.findByRole('group', { name: 'Resource graph' })
    for (const name of ['web', 'web-rs', 'web-1', 'web-2', 'n1', 'n2']) {
      expect(await within(graph).findByText(name)).toBeInTheDocument()
    }
    expect(within(graph).getByText('CrashLoopBackOff')).toBeInTheDocument()
  })

  it('has a legend', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')

    const legend = await screen.findByRole('list', { name: 'Legend' })
    expect(legend).toHaveTextContent('Healthy')
    expect(legend).toHaveTextContent('Solid line: owns')
    expect(legend).toHaveTextContent('Dashed line: runs on')
  })
})

describe('what is requested', () => {
  it('asks for the findings view of every namespace by default, adding nothing to the request', async () => {
    const requested = server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')
    await screen.findByText('6 resources, 3 needing attention')

    expect(requested.filter((u) => u.startsWith(TOPOLOGY))).toEqual([TOPOLOGY])
    expect(requested).not.toContain('/api/v1/diagnose') // the topology carries its own findings
  })

  it('reads the context, namespace and view from the address', async () => {
    const requested = server({ [`${TOPOLOGY}?context=alpha&namespace=shop&view=all`]: () => json(topology({ view: 'all' })) })
    renderApp('/topology?view=all&namespace=shop&context=alpha')

    expect(await screen.findByText('6 resources, 3 needing attention')).toBeInTheDocument()
    expect(requested).toContain(`${TOPOLOGY}?context=alpha&namespace=shop&view=all`)
    expect(screen.getByLabelText('Show')).toHaveValue('all')
    expect(screen.getByLabelText('Namespace')).toHaveValue('shop')
  })

  it('opens with the resource named in the address already selected', async () => {
    server({ [`${TOPOLOGY}?namespace=shop&view=all`]: () => json(topology({ view: 'all' })) })
    renderApp('/topology?view=all&namespace=shop&select=Deployment%2Fshop%2Fweb')

    expect(await screen.findByRole('heading', { level: 3, name: /web/ })).toBeInTheDocument()
    expect(screen.queryByText(/to see its details/)).not.toBeInTheDocument()
  })

  it('switches to every resource, keeping that in the address', async () => {
    const requested = server({ [TOPOLOGY]: () => json(topology()), [`${TOPOLOGY}?view=all`]: () => json(topology({ view: 'all' })) })
    renderApp('/topology')
    await screen.findByText('6 resources, 3 needing attention')

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'all')

    await waitFor(() => expect(requested).toContain(`${TOPOLOGY}?view=all`))
    expect(currentAddress()).toBe('/topology?view=all')

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'findings')
    expect(currentAddress()).toBe('/topology') // the default leaves nothing in the address
  })

  it('filters by namespace', async () => {
    const requested = server({ [TOPOLOGY]: () => json(topology()), [`${TOPOLOGY}?namespace=shop`]: () => json(topology({ namespace: 'shop' })) })
    renderApp('/topology')
    await screen.findByText('6 resources, 3 needing attention')

    await userEvent.type(screen.getByLabelText('Namespace'), 'shop{Enter}')

    await waitFor(() => expect(requested).toContain(`${TOPOLOGY}?namespace=shop`))
    expect(currentAddress()).toBe('/topology?namespace=shop')
  })

  it('does not request an invalid namespace in the address, and says why', async () => {
    const requested = server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?namespace=Bad_NS')

    expect(await screen.findByText('6 resources, 3 needing attention')).toBeInTheDocument()
    expect(requested.filter((u) => u.startsWith(TOPOLOGY))).toEqual([TOPOLOGY])
    expect(screen.getByText(/Not a valid namespace name/)).toBeInTheDocument()
  })

  it('ignores an unknown view or display in the address', async () => {
    const requested = server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?view=everything&display=hologram')

    expect(await screen.findByRole('group', { name: 'Resource graph' })).toBeInTheDocument()
    expect(requested.filter((u) => u.startsWith(TOPOLOGY))).toEqual([TOPOLOGY])
    expect(screen.getByLabelText('Show')).toHaveValue('findings')
  })

  it('keeps the selected context when a filter changes', async () => {
    const requested = server({ [`${TOPOLOGY}?context=alpha`]: () => json(topology()), [`${TOPOLOGY}?context=alpha&view=all`]: () => json(topology()) })
    renderApp('/topology?context=alpha')
    await screen.findByText('6 resources, 3 needing attention')

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'all')

    await waitFor(() => expect(requested).toContain(`${TOPOLOGY}?context=alpha&view=all`))
    expect(currentAddress()).toBe('/topology?context=alpha&view=all')
  })
})

describe('the list display', () => {
  it('shows the same resources as a list, chosen from the buttons and kept in the address', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')
    await screen.findByRole('group', { name: 'Resource graph' })

    await userEvent.click(screen.getByRole('button', { name: 'List' }))

    expect(await screen.findByRole('list', { name: 'Workloads' })).toBeInTheDocument()
    expect(screen.queryByRole('group', { name: 'Resource graph' })).not.toBeInTheDocument()
    expect(currentAddress()).toBe('/topology?display=list')
    expect(screen.getByRole('button', { name: 'List' })).toHaveAttribute('aria-pressed', 'true')

    await userEvent.click(screen.getByRole('button', { name: 'Graph' }))
    expect(currentAddress()).toBe('/topology')
  })

  it('opens in the list when the address says so, without loading the graph library', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?display=list')

    expect(await screen.findByRole('list', { name: 'Workloads' })).toBeInTheDocument()
    expect(screen.queryByRole('group', { name: 'Resource graph' })).not.toBeInTheDocument()
  })
})

describe('selecting a resource', () => {
  it('invites a choice before anything is selected', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?display=list')

    expect(await screen.findByText('Select a resource to see its details.')).toBeInTheDocument()
  })

  it('shows the details of a resource chosen in the list', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?display=list')
    await screen.findByRole('list', { name: 'Workloads' })

    await userEvent.click(screen.getByRole('button', { name: 'web-1' }))

    const details = screen.getByRole('heading', { name: 'Pod web-1' }).closest('section')!
    expect(details).toHaveTextContent('Unhealthy: CrashLoopBackOff')
    expect(details).toHaveTextContent('Pod is in CrashLoopBackOff')
    expect(within(details).getByRole('link', { name: 'See these in Findings' })).toHaveAttribute('href', '/findings?namespace=shop')
  })

  it('shows the details of a resource chosen in the graph', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')
    const graph = await screen.findByRole('group', { name: 'Resource graph' })

    expect(screen.getByText('Select a resource in the graph to see its details.')).toBeInTheDocument()

    // fireEvent: userEvent's mousedown reaches d3-zoom, which jsdom cannot give a window.
    fireEvent.click(await within(graph).findByText('web-1'))

    expect(await screen.findByRole('heading', { name: 'Pod web-1' })).toBeInTheDocument()
  })

  it('passes the selected context on to the findings link', async () => {
    server({ [`${TOPOLOGY}?context=alpha`]: () => json(topology()) })
    renderApp('/topology?display=list&context=alpha')
    await screen.findByRole('list', { name: 'Workloads' })

    await userEvent.click(screen.getByRole('button', { name: 'web' }))

    expect(screen.getByRole('link', { name: 'See these in Findings' })).toHaveAttribute('href', '/findings?context=alpha&namespace=shop')
  })

  it('forgets the selection while the data for a new view loads', async () => {
    server({ [TOPOLOGY]: () => json(topology()), [`${TOPOLOGY}?view=all`]: () => json(topology({ view: 'all' })) })
    renderApp('/topology?display=list')
    await screen.findByRole('list', { name: 'Workloads' })
    await userEvent.click(screen.getByRole('button', { name: 'web-1' }))
    expect(screen.getByRole('heading', { name: 'Pod web-1' })).toBeInTheDocument()

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'all')

    await screen.findByText('Select a resource to see its details.')
    expect(screen.queryByRole('heading', { name: 'Pod web-1' })).not.toBeInTheDocument()
  })

  it('shows no details for a resource that the view coming back from the cache does not contain', async () => {
    // "All resources" has a node the findings view does not. Selecting it, then returning to the cached
    // findings view, must not leave details for something that is not there.
    const everything = topology({ view: 'all' })
    everything.nodes.push({ detail: 'Ready', findings: [], id: 'Node/n3', kind: 'Node', name: 'n3', status: 'healthy' })
    server({ [TOPOLOGY]: () => json(topology()), [`${TOPOLOGY}?view=all`]: () => json(everything) })
    renderApp('/topology?display=list', { keepCache: true })
    await screen.findByRole('list', { name: 'Workloads' })

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'all')
    await userEvent.click(await screen.findByRole('button', { name: 'n3' }))
    expect(screen.getByRole('heading', { name: 'Node n3' })).toBeInTheDocument()

    await userEvent.selectOptions(screen.getByLabelText('Show'), 'findings') // straight from the cache

    expect(await screen.findByText('Select a resource to see its details.')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Node n3' })).not.toBeInTheDocument()
  })

  it('keeps the selection when only the display changes', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology?display=list')
    await screen.findByRole('list', { name: 'Workloads' })
    await userEvent.click(screen.getByRole('button', { name: 'web-1' }))

    await userEvent.click(screen.getByRole('button', { name: 'Graph' }))

    await screen.findByRole('group', { name: 'Resource graph' })
    expect(screen.getByRole('heading', { name: 'Pod web-1' })).toBeInTheDocument()
  })
})

describe('what is left out', () => {
  it('says how many pods are not shown, and that the unhealthy ones always are', async () => {
    server({ [TOPOLOGY]: () => json(topology({ omitted: 25 })) })
    renderApp('/topology')

    const note = await screen.findByRole('note')
    expect(note).toHaveTextContent('25 pods are not shown')
    expect(note).toHaveTextContent('Pods that need attention are always shown')
  })

  it('uses the singular for one pod', async () => {
    server({ [TOPOLOGY]: () => json(topology({ omitted: 1 })) })
    renderApp('/topology')

    expect(await screen.findByRole('note')).toHaveTextContent('1 pod is not shown')
  })

  it('says nothing when nothing was left out', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')
    await screen.findByText('6 resources, 3 needing attention')

    expect(screen.queryByRole('note')).not.toBeInTheDocument()
  })
})

describe('states', () => {
  it('says there is nothing to show when there are no findings, and how to see more', async () => {
    server({ [TOPOLOGY]: () => json(none) })
    renderApp('/topology')

    expect(await screen.findByText('Nothing to show: there are no findings.')).toBeInTheDocument()
    expect(screen.getByText(/Choose "All resources"/)).toBeInTheDocument()
    expect(screen.queryByRole('group', { name: 'Display' })).not.toBeInTheDocument()
  })

  it('says there are no resources when everything was asked for and nothing came back', async () => {
    server({ [`${TOPOLOGY}?view=all`]: () => json({ ...none, view: 'all' }) })
    renderApp('/topology?view=all')

    expect(await screen.findByText('No resources found.')).toBeInTheDocument()
  })

  it('shows a loading state, announced to screen readers', () => {
    server({ [TOPOLOGY]: () => new Promise<Response>(() => {}) })
    renderApp('/topology')

    expect(screen.getByText('Loading topology')).toBeInTheDocument()
  })

  it('reports a failure with its reason and lets the user retry', async () => {
    let attempts = 0
    server({ [TOPOLOGY]: () => (++attempts === 1 ? json({ error: 'discovery timed out' }, 502) : json(topology())) })
    renderApp('/topology')

    const alert = await screen.findByRole('alert')
    expect(alert).toHaveTextContent('discovery timed out')

    await userEvent.click(within(alert).getByRole('button', { name: 'Retry' }))

    expect(await screen.findByText('6 resources, 3 needing attention')).toBeInTheDocument()
  })

  it('keeps the filters on screen when it fails, so they can be changed', async () => {
    server({ [TOPOLOGY]: () => json({ error: 'boom' }, 500) })
    renderApp('/topology')

    await screen.findByRole('alert')
    expect(screen.getByLabelText('Show')).toBeInTheDocument()
    expect(screen.getByLabelText('Namespace')).toBeInTheDocument()
  })

  it('switches cluster with the context switcher', async () => {
    const other = topology({ clusterName: 'alpha', edges: [], nodes: [{ detail: 'Running', findings: [], id: 'Pod/x/only', kind: 'Pod', name: 'only', namespace: 'x', status: 'healthy' }] })
    server({ '/api/v1/contexts': () => json(contextList()), [TOPOLOGY]: () => json(topology()), [`${TOPOLOGY}?context=alpha`]: () => json(other) })
    renderApp('/topology?display=list')
    await screen.findByText('6 resources, 3 needing attention')

    await userEvent.selectOptions(await screen.findByLabelText('Context'), 'alpha')

    expect(await screen.findByText('1 resource, none needing attention')).toBeInTheDocument()
    expect(currentAddress()).toBe('/topology?display=list&context=alpha')
  })

  it('is a tab in the navigation, marked when open', async () => {
    server({ [TOPOLOGY]: () => json(topology()) })
    renderApp('/topology')
    await screen.findByText('6 resources, 3 needing attention')

    expect(within(screen.getByRole('navigation', { name: 'Main' })).getByRole('link', { name: 'Topology' })).toHaveAttribute('aria-current', 'page')
  })
})