import { useIsFetching, useQueryClient } from '@tanstack/react-query'

/**
 * useQueryInfo is a function that summarises the queries on screen: when data was last fetched, and which context the
 * responses came from. It re-evaluates whenever a fetch starts or finishes.
 */
export function useQueryInfo(): { updatedAt: number; servedContext: string | undefined } {
  useIsFetching()

  const queries = useQueryClient().getQueryCache().findAll({ type: 'active' })

  let updatedAt = 0
  let servedContext: string | undefined

  for (const query of queries) {
    updatedAt = Math.max(updatedAt, query.state.dataUpdatedAt)

    // Health and diagnose responses name the context as clusterName; cluster info calls it context.
    const data = query.state.data as { clusterName?: unknown; context?: unknown } | undefined
    const name = data?.clusterName ?? data?.context

    if (servedContext === undefined && typeof name === 'string') servedContext = name
  }

  return { updatedAt, servedContext }
}