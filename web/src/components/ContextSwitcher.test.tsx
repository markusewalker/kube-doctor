import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { contextList } from '@/test/fixtures'

import { ContextSwitcher } from './ContextSwitcher'

describe('ContextSwitcher', () => {
  it('is a labelled select listing every context, with the default marked', () => {
    render(<ContextSwitcher list={contextList()} value={null} onChange={() => {}} />)

    const select = screen.getByLabelText('Context')
    expect(select.tagName).toBe('SELECT')
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['alpha', 'beta (default)'])
  })

  it('shows the default when nothing is selected, and the selection otherwise', () => {
    const { rerender } = render(<ContextSwitcher list={contextList()} value={null} onChange={() => {}} />)
    expect(screen.getByLabelText('Context')).toHaveValue('beta')

    rerender(<ContextSwitcher list={contextList()} value="alpha" onChange={() => {}} />)
    expect(screen.getByLabelText('Context')).toHaveValue('alpha')
  })

  it('reports a different context by name', async () => {
    const onChange = vi.fn()
    render(<ContextSwitcher list={contextList()} value={null} onChange={onChange} />)

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'alpha')

    expect(onChange).toHaveBeenCalledWith('alpha')
  })

  it('reports choosing the default as "no selection", so the address stays clean', async () => {
    const onChange = vi.fn()
    render(<ContextSwitcher list={contextList()} value="alpha" onChange={onChange} />)

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'beta')

    expect(onChange).toHaveBeenCalledWith(null)
  })

  it('asks for a choice when the kubeconfig has no current-context', async () => {
    const onChange = vi.fn()
    const list = contextList({ current: '', contexts: contextList().contexts.map((c) => ({ ...c, current: false })) })
    render(<ContextSwitcher list={list} value={null} onChange={onChange} />)

    const placeholder = screen.getByRole('option', { name: 'Choose a context' })
    expect(placeholder).toBeDisabled()
    expect(screen.getByLabelText('Context')).toHaveValue('')
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Choose a context', 'alpha', 'beta'])

    await userEvent.selectOptions(screen.getByLabelText('Context'), 'beta')
    expect(onChange).toHaveBeenCalledWith('beta') // there is no default to fall back to, so it is explicit
  })
})