import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { FindingsFilters } from './FindingsFilters'

function setup(props: Partial<React.ComponentProps<typeof FindingsFilters>> = {}) {
  const onMinSeverity = vi.fn()
  const onNamespace = vi.fn()

  render(<FindingsFilters minSeverity="info" namespace="" onMinSeverity={onMinSeverity} onNamespace={onNamespace} {...props} />)

  return { onMinSeverity, onNamespace, namespace: () => screen.getByLabelText('Namespace') }
}

describe('severity filter', () => {
  it('offers every level, from "all" down to "critical only"', () => {
    setup()

    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual([
      'All severities',
      'Low and above',
      'Medium and above',
      'High and above',
      'Critical only',
    ])
  })

  it('shows the applied level and reports a change', async () => {
    const { onMinSeverity } = setup({ minSeverity: 'high' })

    expect(screen.getByLabelText('Severity')).toHaveValue('high')

    await userEvent.selectOptions(screen.getByLabelText('Severity'), 'critical')
    expect(onMinSeverity).toHaveBeenCalledWith('critical')

    await userEvent.selectOptions(screen.getByLabelText('Severity'), 'info')
    expect(onMinSeverity).toHaveBeenCalledWith('info')
  })
})

describe('namespace filter', () => {
  it('shows the applied namespace', () => {
    expect(setup({ namespace: 'shop' }).namespace()).toHaveValue('shop')
  })

  it('is empty, with a hint, when every namespace is shown', () => {
    const { namespace } = setup()

    expect(namespace()).toHaveValue('')
    expect(namespace()).toHaveAttribute('placeholder', 'All namespaces')
  })

  it('applies a valid namespace when Enter is pressed', async () => {
    const { onNamespace, namespace } = setup()

    await userEvent.type(namespace(), 'kube-system{Enter}')

    expect(onNamespace).toHaveBeenCalledExactlyOnceWith('kube-system')
  })

  it('applies it when the field is left, trimming spaces', async () => {
    const { onNamespace, namespace } = setup()

    await userEvent.type(namespace(), '  shop  ')
    await userEvent.tab()

    expect(onNamespace).toHaveBeenCalledExactlyOnceWith('shop')
  })

  it('clears the filter when the field is emptied', async () => {
    const { onNamespace, namespace } = setup({ namespace: 'shop' })

    await userEvent.clear(namespace())
    await userEvent.tab()

    expect(onNamespace).toHaveBeenCalledExactlyOnceWith('')
  })

  it('does nothing when the value did not change', async () => {
    const { onNamespace, namespace } = setup({ namespace: 'shop' })

    await userEvent.click(namespace())
    await userEvent.tab()

    expect(onNamespace).not.toHaveBeenCalled()
  })

  it('refuses an invalid name, says why and applies nothing', async () => {
    const { onNamespace, namespace } = setup()

    await userEvent.type(namespace(), 'Bad_NS{Enter}')

    expect(onNamespace).not.toHaveBeenCalled()
    expect(namespace()).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText(/Not a valid namespace name/)).toBeInTheDocument()
    expect(namespace()).toHaveAccessibleDescription(/Not a valid namespace name/)
  })

  it('takes the message away once the value is fixed', async () => {
    const { onNamespace, namespace } = setup()

    await userEvent.type(namespace(), 'Bad_NS{Enter}')
    await userEvent.clear(namespace())
    await userEvent.type(namespace(), 'good{Enter}')

    expect(onNamespace).toHaveBeenCalledExactlyOnceWith('good')
    expect(screen.queryByText(/Not a valid namespace name/)).not.toBeInTheDocument()
    expect(namespace()).toHaveAttribute('aria-invalid', 'false')
  })

  it('also explains an invalid namespace that arrived in the address', () => {
    const { namespace } = setup({ namespace: 'Bad_NS' })

    expect(namespace()).toHaveValue('Bad_NS')
    expect(namespace()).toHaveAttribute('aria-invalid', 'true')
    expect(screen.getByText(/Not a valid namespace name/)).toBeInTheDocument()
  })
})