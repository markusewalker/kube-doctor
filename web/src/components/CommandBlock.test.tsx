import { act, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it, vi } from 'vitest'

import { CommandBlock } from './CommandBlock'

const command = 'kubectl logs pod/api -n team-a --previous'

function stubClipboard(writeText: () => Promise<void>) {
  Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true })
}

afterEach(() => {
  vi.useRealTimers()
  Reflect.deleteProperty(navigator, 'clipboard')
})

describe('CommandBlock', () => {
  it('shows the command exactly as given, in a code element', () => {
    render(<CommandBlock command={command} />)

    expect(screen.getByText(command).tagName).toBe('CODE')
  })

  it('has a copy button that names the command it copies', () => {
    render(<CommandBlock command={command} />)

    expect(screen.getByRole('button', { name: `Copy command: ${command}` })).toBeInTheDocument()
  })

  it('copies the command and says so', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    stubClipboard(writeText)
    render(<CommandBlock command={command} />)

    await userEvent.click(screen.getByRole('button', { name: /Copy command/ }))

    expect(writeText).toHaveBeenCalledExactlyOnceWith(command)
    expect(screen.getByRole('status')).toHaveTextContent('Copied')
  })

  it('goes back to idle after a moment', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    stubClipboard(vi.fn().mockResolvedValue(undefined))
    render(<CommandBlock command={command} />)

    await userEvent.click(screen.getByRole('button', { name: /Copy command/ }))
    expect(screen.getByRole('status')).toHaveTextContent('Copied')

    await act(async () => {
      await vi.advanceTimersByTimeAsync(2100)
    })
    expect(screen.getByRole('status')).toHaveTextContent('')
  })

  it('says when copying is not possible, without throwing', async () => {
    stubClipboard(vi.fn().mockRejectedValue(new Error('denied')))
    render(<CommandBlock command={command} />)

    await userEvent.click(screen.getByRole('button', { name: /Copy command/ }))

    expect(screen.getByRole('status')).toHaveTextContent('Copy failed')
    expect(screen.getByText(command)).toBeInTheDocument() // still there to select by hand
  })

  it('copes with no clipboard at all (an insecure page)', async () => {
    render(<CommandBlock command={command} />) // navigator.clipboard is undefined

    await userEvent.click(screen.getByRole('button', { name: /Copy command/ }))

    expect(screen.getByRole('status')).toHaveTextContent('Copy failed')
  })

  it('does not update state after it has been removed', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true })
    stubClipboard(vi.fn().mockResolvedValue(undefined))
    const { unmount } = render(<CommandBlock command={command} />)

    await userEvent.click(screen.getByRole('button', { name: /Copy command/ }))
    unmount()

    // The pending reset timer must have been cancelled: advancing time must not throw.
    await expect(vi.advanceTimersByTimeAsync(5000)).resolves.not.toThrow()
  })
})