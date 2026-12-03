import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { topology } from '@/test/fixtures'

import { TopologyList } from './TopologyList'

const setup = (selectedId: string | null = null, data = topology()) => {
  const onSelect = vi.fn()
  render(<TopologyList topology={data} selectedId={selectedId} onSelect={onSelect} />)

  return { onSelect }
}

describe('TopologyList', () => {
  it('nests replica sets and pods under their deployment, with the nodes listed apart', () => {
    setup()

    const workloads = screen.getByRole('list', { name: 'Workloads' })

    // Reading order: the deployment, then its replica set, then that replica set's pods.
    expect(within(workloads).getAllByRole('button').map((b) => b.textContent)).toEqual(['web', 'web-rs', 'web-1', 'web-2'])

    const nodes = screen.getByRole('list', { name: 'Nodes' })
    expect(within(nodes).getByRole('button', { name: 'n1' })).toBeInTheDocument()
    expect(within(nodes).getByRole('button', { name: 'n2' })).toBeInTheDocument()
    expect(within(workloads).queryByRole('button', { name: 'n1' })).not.toBeInTheDocument()
  })

  it('shows each resource with its kind, health and how many findings concern it', () => {
    setup()

    const web = screen.getByRole('button', { name: 'web' }).closest('div')!
    expect(web).toHaveTextContent('Deployment')
    expect(web).toHaveTextContent('1 of 3 available')
    expect(web).toHaveTextContent('1 finding')

    const healthy = screen.getByRole('button', { name: 'web-2' }).closest('div')!
    expect(healthy).toHaveTextContent('Running')
    expect(healthy).not.toHaveTextContent('finding')
  })

  it('says which node each pod runs on', () => {
    setup()

    expect(screen.getByRole('button', { name: 'web-1' }).closest('div')).toHaveTextContent('on n1')
    expect(screen.getByRole('button', { name: 'web-2' }).closest('div')).toHaveTextContent('on n2')
  })

  it('pluralises the findings count', () => {
    const data = topology()
    data.nodes[0]!.findings.push({ id: 'b', severity: 'low', title: 'Another' })
    setup(null, data)

    expect(screen.getByRole('button', { name: 'web' }).closest('div')).toHaveTextContent('2 findings')
  })

  it('selects a resource when its name is pressed', async () => {
    const { onSelect } = setup()

    await userEvent.click(screen.getByRole('button', { name: 'web-1' }))

    expect(onSelect).toHaveBeenCalledExactlyOnceWith('Pod/shop/web-1')
  })

  it('marks the selected resource, and only that one', () => {
    setup('Pod/shop/web-1')

    expect(screen.getByRole('button', { name: 'web-1' })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByRole('button', { name: 'web-2' })).toHaveAttribute('aria-pressed', 'false')
  })

  it('shows the "+N more pods" placeholder as not shown, without a health', () => {
    const data = topology()
    data.nodes.push({ detail: 'not shown to keep the graph readable', findings: [], id: 'more:ReplicaSet/shop/web-rs', kind: 'More', name: '+25 more pods', namespace: 'shop', status: 'idle' })
    data.edges.push({ from: 'ReplicaSet/shop/web-rs', kind: 'owns', to: 'more:ReplicaSet/shop/web-rs' })
    setup(null, data)

    const row = screen.getByRole('button', { name: '+25 more pods' }).closest('div')!
    expect(row).toHaveTextContent('Not shown')
    expect(row).not.toHaveTextContent('Idle')
  })

  it('says so when there are no workloads, and omits an empty nodes section', () => {
    setup(null, topology({ edges: [], nodes: [] }))

    expect(screen.getByText('No workloads.')).toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Nodes' })).not.toBeInTheDocument()
  })
})