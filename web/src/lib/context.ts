import { withParams } from '@/api/path'
import type { ContextList, ContextWarning } from '@/api/types'

const PARAM = 'context'

/** contextFromSearch is a function that reads the selected context from a query string such as "?context=prod". */
export function contextFromSearch(search: string): string | null {
  return new URLSearchParams(search).get(PARAM) || null
}

/**
 * searchWithContext is a function that returns the query string with the context set, or removed when null. Other
 * parameters are kept. The result is "" or starts with "?".
 */
export function searchWithContext(search: string, context: string | null): string {
  const params = new URLSearchParams(search)

  if (context === null) params.delete(PARAM)
  else params.set(PARAM, context)

  const next = params.toString()

  return next ? `?${next}` : ''
}

/** withContext is a function that adds the context to an API path; null leaves the server to use its default. */
export function withContext(path: string, context: string | null): string {
  return withParams(path, { [PARAM]: context })
}

/**
 * resolveContext is a function that decides which context to query. A selection is kept until the list is known; once
 * it is, a selection that is not in it (a stale link, or a context removed from the kubeconfig)
 * falls back to the default (null).
 */
export function resolveContext(selected: string | null, list: ContextList | undefined): string | null {
  if (selected === null || list === undefined) return selected

  return list.contexts.some((c) => c.name === selected) ? selected : null
}

/** warningsFor is a function that returns the kubeconfig warnings that mention the named context. */
export function warningsFor(list: ContextList, name: string | undefined): ContextWarning[] {
  if (!name) return []

  return list.warnings.filter((w) => w.contexts.includes(name))
}