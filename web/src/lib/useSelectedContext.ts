import { useCallback } from 'react'
import { useLocation, useNavigate } from 'react-router'

import { contextFromSearch, searchWithContext } from './context'

/**
 * useSelectedContext is a function that reads the chosen kubeconfig context from the address.
 */
export function useSelectedContext(): [string | null, (context: string | null) => void] {
  const { pathname, search, hash } = useLocation()
  const navigate = useNavigate()

  const select = useCallback(
    (context: string | null) => navigate({ pathname, search: searchWithContext(search, context), hash }, { replace: true }),
    [navigate, pathname, search, hash],
  )

  return [contextFromSearch(search), select]
}