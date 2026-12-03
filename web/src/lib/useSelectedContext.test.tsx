import { act, renderHook } from '@testing-library/react'
import type { ReactNode } from 'react'
import { MemoryRouter, useLocation, useNavigationType } from 'react-router'
import { describe, expect, it } from 'vitest'

import { useSelectedContext } from './useSelectedContext'

/** setup renders the hook at an address and also exposes the router's current location. */
function setup(initial: string) {
  const wrapper = ({ children }: { children: ReactNode }) => <MemoryRouter initialEntries={[initial]}>{children}</MemoryRouter>

  return renderHook(() => ({ hook: useSelectedContext(), location: useLocation() }), { wrapper })
}

const address = (result: { current: { location: { pathname: string; search: string; hash: string } } }) => {
  const { pathname, search, hash } = result.current.location

  return pathname + search + hash
}

describe('useSelectedContext', () => {
  it('reads the context from the address, and is null without one', () => {
    expect(setup('/?context=alpha').result.current.hook[0]).toBe('alpha')
    expect(setup('/').result.current.hook[0]).toBeNull()
    expect(setup('/findings?minSeverity=high').result.current.hook[0]).toBeNull()
  })

  it('sets the context, keeping the path, other parameters and the hash', () => {
    const { result } = setup('/findings?minSeverity=high#cause-2')

    act(() => result.current.hook[1]('alpha'))

    expect(result.current.hook[0]).toBe('alpha')
    expect(address(result)).toBe('/findings?minSeverity=high&context=alpha#cause-2')
  })

  it('clears the context, keeping everything else', () => {
    const { result } = setup('/findings?context=alpha&namespace=shop')

    act(() => result.current.hook[1](null))

    expect(result.current.hook[0]).toBeNull()
    expect(address(result)).toBe('/findings?namespace=shop')
  })

  it('leaves no query string at all when nothing remains', () => {
    const { result } = setup('/?context=alpha')

    act(() => result.current.hook[1](null))

    expect(address(result)).toBe('/')
  })

  it('replaces the history entry instead of adding one, so switching context does not fill the back button', () => {
    const wrapper = ({ children }: { children: ReactNode }) => <MemoryRouter initialEntries={['/?context=a']}>{children}</MemoryRouter>
    const { result } = renderHook(() => ({ hook: useSelectedContext(), type: useNavigationType() }), { wrapper })

    expect(result.current.type).toBe('POP') // the initial entry

    act(() => result.current.hook[1]('b'))
    expect(result.current.type).toBe('REPLACE')

    act(() => result.current.hook[1](null))
    expect(result.current.type).toBe('REPLACE')
  })
})