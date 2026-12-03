import { render, screen } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'

import { topology } from '@/test/fixtures'

import { NodeDetails } from './NodeDetails'

function setup(id: string, context: string | null = null, data = topology()) {
  const node = data.nodes.find((n) => n.id === id)!

  render(
    <MemoryRouter>
      <NodeDetails topology={data} node={node} context={context} />
    </MemoryRouter>,
  )
}

describe('NodeDetails', () => {
  it('names the resource and says how healthy it is, and why', () => {
    setup('Pod/shop/web-1')

    expect(screen.getByRole('heading', { name: 'Pod web-1' })).toBeInTheDocument()
    expect(screen.getByText('Unhealthy: CrashLoopBackOff')).toBeInTheDocument()
    expect(screen.getByText('shop')).toBeInTheDocument()
  })

  it('says how it connects to the other resources', () => {
    setup('ReplicaSet/shop/web-rs')

    expect(screen.getByText('Owned by').nextElementSibling).toHaveTextContent('Deployment web')
    expect(screen.getByText('Owns').nextElementSibling).toHaveTextContent('Pod web-1, Pod web-2')
  })

  it('says where a pod runs, and what a node hosts', () => {
    setup('Pod/shop/web-1')
    expect(screen.getByText('Runs on').nextElementSibling).toHaveTextContent('Node n1')
  })

  it('lists what a node hosts', () => {
    setup('Node/n1')

    expect(screen.getByText('Hosts').nextElementSibling).toHaveTextContent('Pod web-1')
  })

  it('has no namespace row for a cluster-scoped resource', () => {
    setup('Node/n1')

    expect(screen.queryByText('Namespace')).not.toBeInTheDocument()
  })

  it('lists the findings about it, with their severity, and links to them', () => {
    setup('Deployment/shop/web')

    expect(screen.getByText('Deployment has unavailable replicas')).toBeInTheDocument()
    expect(screen.getByText('Critical')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'See these in Findings' })).toHaveAttribute('href', '/findings?namespace=shop')
  })

  it('keeps the selected context in the link', () => {
    setup('Deployment/shop/web', 'alpha')

    expect(screen.getByRole('link', { name: 'See these in Findings' })).toHaveAttribute('href', '/findings?context=alpha&namespace=shop')
  })

  it('encodes a context name so it cannot alter the link', () => {
    setup('Deployment/shop/web', 'a&b=c')

    expect(screen.getByRole('link', { name: 'See these in Findings' })).toHaveAttribute('href', '/findings?context=a%26b%3Dc&namespace=shop')
  })

  it('shows no findings section, and no link, for a resource with no findings', () => {
    setup('Pod/shop/web-2')

    expect(screen.queryByText('Findings')).not.toBeInTheDocument()
    expect(screen.queryByRole('link')).not.toBeInTheDocument()
  })

  it('explains the "+N more pods" placeholder without a health', () => {
    const data = topology()
    data.nodes.push({ detail: 'not shown to keep the graph readable', findings: [], id: 'more:x', kind: 'More', name: '+3 more pods', namespace: 'shop', status: 'idle' })
    setup('more:x', null, data)

    expect(screen.getByRole('heading', { name: '+3 more pods' })).toBeInTheDocument()
    expect(screen.getByText('not shown to keep the graph readable')).toBeInTheDocument()
    expect(screen.queryByText(/Idle/)).not.toBeInTheDocument()
  })
})