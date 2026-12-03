import { describe, expect, it, vi } from 'vitest'

import { json } from '@/test/fixtures'

import { ApiError, getJSON, sendJSON } from './client'

describe('getJSON', () => {
  it('returns the parsed body and asks for JSON', async () => {
    const fetchMock = vi.fn().mockResolvedValue(json({ status: 'ok' }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(getJSON('/healthz')).resolves.toEqual({ status: 'ok' })
    expect(fetchMock).toHaveBeenCalledWith('/healthz', expect.objectContaining({ headers: { Accept: 'application/json' } }))
  })

  it("throws the server's error message with the status", async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ error: 'invalid namespace' }, 400)))

    await expect(getJSON('/x')).rejects.toMatchObject({ name: 'ApiError', status: 400, message: 'invalid namespace' })
  })

  it('falls back to a generic message when an error has no recognisable body', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ unexpected: true }, 502)))

    await expect(getJSON('/x')).rejects.toMatchObject({ status: 502, message: 'Request failed (HTTP 502).' })
  })

  it.each([null, 'text', 42])('ignores a non-object error body (%j)', async (body) => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json(body, 500)))

    await expect(getJSON('/x')).rejects.toMatchObject({ status: 500, message: 'Request failed (HTTP 500).' })
  })

  it('reports a non-JSON response (such as an HTML error page) clearly', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html>oops</html>', { status: 200 })))

    await expect(getJSON('/x')).rejects.toMatchObject({ status: 200, message: 'Unexpected response from the server (HTTP 200).' })
  })

  it('explains when the server cannot be reached', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))

    const error = await getJSON('/x').catch((e: unknown) => e)

    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({ status: 0 })
    expect((error as ApiError).message).toContain('kubedoctor serve')
  })

  it('passes an abort through untouched so cancelled queries are not shown as errors', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new DOMException('aborted', 'AbortError')))

    const error = await getJSON('/x').catch((e: unknown) => e)

    expect(error).toBeInstanceOf(DOMException)
    expect(error).not.toBeInstanceOf(ApiError)
  })
})

describe('sendJSON', () => {
  it('sends the body as JSON with the method asked for', async () => {
    const fetchMock = vi.fn().mockResolvedValue(json({ id: 'x' }, 201))
    vi.stubGlobal('fetch', fetchMock)

    await expect(sendJSON('POST', '/api/v1/reports', { title: 'a' })).resolves.toEqual({ id: 'x' })

    expect(fetchMock).toHaveBeenCalledWith('/api/v1/reports', {
      body: '{"title":"a"}',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      method: 'POST',
    })
  })

  it('sends no body and no Content-Type for a delete, and accepts the empty 204 reply', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }))
    vi.stubGlobal('fetch', fetchMock)

    await expect(sendJSON('DELETE', '/api/v1/reports/x')).resolves.toBeUndefined()

    expect(fetchMock).toHaveBeenCalledWith('/api/v1/reports/x', { body: undefined, headers: { Accept: 'application/json' }, method: 'DELETE' })
  })

  it("throws the server's message when a change is refused", async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(json({ error: 'cross-origin requests are not allowed' }, 403)))

    await expect(sendJSON('POST', '/x', {})).rejects.toMatchObject({ status: 403, message: 'cross-origin requests are not allowed' })
  })
})