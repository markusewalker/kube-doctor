import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render } from '@testing-library/react'
import { BrowserRouter } from 'react-router'
import { vi } from 'vitest'

import App from '@/App'

import { json } from './fixtures'

export type Responder = () => Response | Promise<Response>

export interface SentRequest {
  body: unknown
  headers: Record<string, string>
  method: string
  url: string
}

let sentRequests: SentRequest[] = []

export const sent = () => sentRequests

/**
 * server stubs fetch with one responder per full request URL (query string included); any other URL
 * is a 404. A route written "METHOD url" (for example "POST /api/v1/reports") answers only that
 * method. It returns the list of URLs requested, in order.
 */
export function server(routes: Record<string, Responder>): string[] {
  const requested: string[] = []
  sentRequests = []

  vi.stubGlobal(
    'fetch',
    vi.fn(async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'

      requested.push(url)
      sentRequests.push({
        body: typeof init?.body === 'string' ? JSON.parse(init.body) : undefined,
        headers: (init?.headers ?? {}) as Record<string, string>,
        method,
        url,
      })

      return (routes[`${method} ${url}`] ?? (method === 'GET' ? routes[url] : undefined))?.() ?? json({ error: 'not found' }, 404)
    }),
  )

  return requested
}

// renderApp is a function that opens the whole app at an address. By default nothing is cached
// between views, so every change is a fresh load.
export function renderApp(address = '/', { keepCache = false }: { keepCache?: boolean } = {}) {
  window.history.replaceState(null, '', address)

  // No retries, and no caching unless asked for, so failures show up immediately.
  const client = new QueryClient({ defaultOptions: { queries: { retry: false, gcTime: keepCache ? Infinity : 0 } } })

  return render(
    <QueryClientProvider client={client}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>,
  )
}

// currentAddress is the path, query string and hash the browser is at.
export const currentAddress = () => window.location.pathname + window.location.search + window.location.hash