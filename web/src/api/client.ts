export class ApiError extends Error {
  readonly status: number

  constructor(status: number, message: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

// getJSON is a function that fetches an API path and returns the parsed body, or throws an ApiError.
export function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  return call<T>(path, { headers: { Accept: 'application/json' }, signal })
}

// sendJSON is a function that changes one of KubeDoctor's own saved reports. The Content-Type is what
// makes the server accept it: a web page on another origin cannot send it without a preflight, which 
// the server never grants.
export function sendJSON<T>(method: 'POST' | 'PATCH' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  return call<T>(path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
}

async function call<T>(path: string, init: RequestInit): Promise<T> {
  let response: Response

  try {
    response = await fetch(path, init)
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') throw error

    throw new ApiError(0, 'Could not reach the KubeDoctor server. Is `kubedoctor serve` running?')
  }

  if (response.status === 204) return undefined as T

  let body: unknown

  try {
    body = await response.json()
  } catch {
    throw new ApiError(response.status, `Unexpected response from the server (HTTP ${response.status}).`)
  }

  if (!response.ok) {
    const message = isErrorBody(body) ? body.error : `Request failed (HTTP ${response.status}).`

    throw new ApiError(response.status, message)
  }

  return body as T
}

// isErrorBody is a function that checks if the response body has an error property of type string.
function isErrorBody(body: unknown): body is { error: string } {
  return typeof body === 'object' && body !== null && typeof (body as { error?: unknown }).error === 'string'
}