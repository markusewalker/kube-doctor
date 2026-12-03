import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { describe, expect, it, vi } from 'vitest'

import { cluster, json } from '@/test/fixtures'

import { useClusterChecks } from './queries'

/** An app-wide default that retries, as in production; a retry delay of 0 keeps the test quick. */
function wrapper() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: 3, retryDelay: 0, gcTime: 0 } } })

  return ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
}

describe('useClusterChecks', () => {
  it('reports an unreachable cluster after one attempt, instead of retrying like other requests', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => json({ error: 'connection refused' }, 502))
    vi.stubGlobal('fetch', fetchMock)

    const { result } = renderHook(() => useClusterChecks(['dead'], new Set(['dead'])), { wrapper: wrapper() })

    await waitFor(() => expect(result.current[0]?.isError).toBe(true))
    await new Promise((resolve) => setTimeout(resolve, 50)) // long enough for any retry to have happened
    expect(fetchMock).toHaveBeenCalledTimes(1)
  })

  it('does not contact a cluster that has not been asked for', async () => {
    const fetchMock = vi.fn().mockImplementation(async () => json(cluster()))
    vi.stubGlobal('fetch', fetchMock)

    renderHook(() => useClusterChecks(['a', 'b'], new Set(['b'])), { wrapper: wrapper() })

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1))
    expect(fetchMock.mock.calls[0]![0]).toBe('/api/v1/cluster?context=b')
  })

  it('returns one result per context, in the order given', async () => {
    vi.stubGlobal('fetch', vi.fn().mockImplementation(async () => json(cluster())))

    const { result } = renderHook(() => useClusterChecks(['a', 'b', 'c'], new Set()), { wrapper: wrapper() })

    expect(result.current).toHaveLength(3)
    expect(result.current.every((q) => q.fetchStatus === 'idle')).toBe(true)
  })
})