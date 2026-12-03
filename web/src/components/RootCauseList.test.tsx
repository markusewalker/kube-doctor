import { render, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { report } from '@/test/fixtures'

import { RootCauseList } from './RootCauseList'

const { findings, rootCauses } = report()

const cause = (n: number) => document.getElementById(`cause-${n}`)!

describe('RootCauseList', () => {
  it('numbers the causes in order, each with an anchor for the findings to link to', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    expect(within(cause(1)).getByRole('heading', { level: 3 })).toHaveTextContent('1. ImagePullFailure')
    expect(within(cause(2)).getByRole('heading', { level: 3 })).toHaveTextContent('2. ApplicationCrash')
    expect(document.getElementById('cause-3')).toBeNull()
  })

  it('shows the confidence, with the reason for it on hover and in the text', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    const badge = within(cause(1)).getByText('high confidence')
    expect(badge).toHaveAttribute('title', 'the container state and 3 pull-failure event(s) agree')
    // Read as a sentence: "Confidence is high because the container state and ... agree."
    expect(cause(1)).toHaveTextContent('Confidence is high because the container state and 3 pull-failure event(s) agree.')
    expect(within(cause(2)).getByText('low confidence')).toBeInTheDocument()
  })

  it('shows the summary, the reason and where the cause lives', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    expect(cause(1)).toHaveTextContent('Pod shop/db-1 cannot pull its container image')
    expect(cause(1)).toHaveTextContent('Reason: pull access denied, repository does not exist (image "db:typo")')
    expect(cause(1)).toHaveTextContent('Found on Pod shop/db-1.')
  })

  it('leaves out the reason line when there is none', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    expect(within(cause(2)).queryByText(/Reason:/)).not.toBeInTheDocument()
  })

  it('lists the findings a cause explains, linking back to them', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    const link = within(cause(1)).getByRole('link', { name: 'Deployment has unavailable replicas' })
    expect(link).toHaveAttribute('href', '#finding-1')
    expect(cause(1)).toHaveTextContent('Explains 1 finding')
    expect(cause(1)).toHaveTextContent('(Deployment shop/db)')
    expect(within(cause(2)).getByRole('link', { name: 'Pod is in CrashLoopBackOff' })).toHaveAttribute('href', '#finding-2')
  })

  it('pluralises, and tolerates a finding that is not in the list (filtered out)', () => {
    const many = [{ ...rootCauses[0]!, findingIds: [findings[0]!.id, 'filtered-out:Pod/x/y'] }]
    render(<RootCauseList causes={many} findings={findings} />)

    expect(cause(1)).toHaveTextContent('Explains 2 findings')
    // The unknown finding is named by its ID, and its link goes nowhere rather than to the wrong card.
    expect(within(cause(1)).getByRole('link', { name: 'filtered-out:Pod/x/y' })).toHaveAttribute('href', '#finding-')
  })

  it('lists the recommended steps in order, each with its description', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    const summary = within(cause(1)).getByText('Recommended steps (2)')
    const steps = summary.closest('details')!
    expect(steps).not.toHaveAttribute('open')
    expect(steps).toHaveTextContent('1. Check the image reference')
    expect(steps).toHaveTextContent('2. Verify registry access')
    expect(within(steps).getByText('Confirm the image name, tag and registry are spelled correctly.')).toBeInTheDocument()
  })

  it('shows each command as the server rendered it, with a copy button', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })

    render(<RootCauseList causes={rootCauses} findings={findings} />)

    expect(within(cause(1)).getByText('kubectl describe pod db-1 -n shop').tagName).toBe('CODE')
    expect(within(cause(1)).getByText('kubectl get pod db-1 -n shop -o=yaml')).toBeInTheDocument()

    await userEvent.click(within(cause(1)).getByRole('button', { name: 'Copy command: kubectl describe pod db-1 -n shop' }))
    expect(writeText).toHaveBeenCalledWith('kubectl describe pod db-1 -n shop')

    Reflect.deleteProperty(navigator, 'clipboard')
  })

  it('shows advice that has no commands without an empty command area', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    const step = within(cause(2)).getByText('Look at the application logs.').closest('li')!
    expect(step).toHaveTextContent('1. Read the logs')
    expect(within(step).queryByRole('button')).not.toBeInTheDocument()
  })

  it('keeps the evidence collapsed, with its count', () => {
    render(<RootCauseList causes={rootCauses} findings={findings} />)

    expect(within(cause(1)).getByText('Evidence (1)')).toBeInTheDocument()
    expect(cause(1).querySelector('details')).not.toHaveAttribute('open')
  })

  it('copes with null evidence and no remediations', () => {
    const bare = [{ ...rootCauses[0]!, evidence: null, remediations: [] }]
    render(<RootCauseList causes={bare} findings={findings} />)

    expect(cause(1).querySelector('details')).toBeNull()
    expect(within(cause(1)).queryByText('Recommended steps')).not.toBeInTheDocument()
  })
})