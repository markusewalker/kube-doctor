import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { report } from '@/test/fixtures'

import { FindingList, causeNumbers } from './FindingList'

describe('causeNumbers', () => {
  it('numbers causes from 1 in order, as the CLI does', () => {
    const { rootCauses } = report()

    expect(causeNumbers(rootCauses).get('deployment-unavailable:Deployment/shop/db')).toEqual([1])
    expect(causeNumbers(rootCauses).get('pod-crashloop:Pod/other/api')).toEqual([2])
  })

  it('lists every cause that explains a finding', () => {
    const base = report().rootCauses[0]!
    const causes = [
      { ...base, findingIds: ['a', 'b'] },
      { ...base, findingIds: ['b'] },
    ]

    expect(causeNumbers(causes).get('a')).toEqual([1])
    expect(causeNumbers(causes).get('b')).toEqual([1, 2])
    expect(causeNumbers(causes).get('c')).toBeUndefined()
  })
})

describe('FindingList', () => {
  const { findings, rootCauses } = report()

  it('lists the findings in the order given', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    expect(screen.getAllByRole('heading', { level: 3 }).map((heading) => heading.textContent)).toEqual([
      'Deployment has unavailable replicas',
      'Pod is in CrashLoopBackOff',
      'Pod containers restarted repeatedly',
    ])
  })

  it('shows the severity, the rule, the resource and the description', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    const first = document.getElementById('finding-1')!
    expect(within(first).getByText('Critical')).toBeInTheDocument()
    expect(within(first).getByText('deployment-unavailable')).toBeInTheDocument()
    expect(first).toHaveTextContent('Deployment shop/db - 0 of 2 desired replicas are available.')
  })

  it('gives each finding an anchor, so causes can link back to it', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    expect(document.getElementById('finding-1')).not.toBeNull()
    expect(document.getElementById('finding-3')).not.toBeNull()
    expect(document.getElementById('finding-4')).toBeNull()
  })

  it('links a finding to the cause that explains it', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    const link = within(document.getElementById('finding-1')!).getByRole('link', { name: 'cause 1' })
    expect(link).toHaveAttribute('href', '#cause-1')
    expect(within(document.getElementById('finding-2')!).getByRole('link', { name: 'cause 2' })).toHaveAttribute('href', '#cause-2')
  })

  it('has no cause line for a finding nothing explains', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    expect(within(document.getElementById('finding-3')!).queryByText(/cause/i)).not.toBeInTheDocument()
  })

  it('lists several causes for one finding, in the plural', () => {
    const base = rootCauses[0]!
    const causes = [
      { ...base, id: 'one', findingIds: [findings[0]!.id] },
      { ...base, id: 'two', findingIds: [findings[0]!.id] },
    ]
    render(<FindingList findings={findings} causes={causes} />)

    const first = document.getElementById('finding-1')!
    expect(first).toHaveTextContent('Probable causes: cause 1, cause 2')
    expect(within(first).getAllByRole('link').map((a) => a.getAttribute('href'))).toEqual(['#cause-1', '#cause-2'])
  })

  it('keeps the evidence collapsed, with its count', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    const first = document.getElementById('finding-1')!
    const details = first.querySelector('details')!
    expect(details).not.toHaveAttribute('open')
    expect(within(first).getByText('Evidence (1)')).toBeInTheDocument()
    expect(within(first).getByText('desired=2 updated=0 ready=0 available=0')).toBeInTheDocument()
  })

  it('handles a finding with null or empty evidence', () => {
    render(<FindingList findings={findings} causes={rootCauses} />)

    expect(document.getElementById('finding-3')!.querySelector('details')).toBeNull() // evidence: null

    const noEvidence = [{ ...findings[0]!, evidence: [] }]
    const { container } = render(<FindingList findings={noEvidence} causes={[]} />)
    expect(container.querySelector('details')).toBeNull()
  })

  it('omits the dash when a finding has no description', () => {
    const bare = [{ ...findings[0]!, description: '' }]
    render(<FindingList findings={bare} causes={[]} />)

    expect(screen.getByText('Deployment shop/db')).toBeInTheDocument()
  })

  it('renders nothing for no findings', () => {
    const { container } = render(<FindingList findings={[]} causes={[]} />)

    expect(container.querySelectorAll('li')).toHaveLength(0)
  })
})