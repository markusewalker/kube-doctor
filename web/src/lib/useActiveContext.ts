import { useOutletContext } from 'react-router'

export interface LayoutContext {
  context: string | null
}

export function useActiveContext(): string | null {
  return useOutletContext<LayoutContext>().context
}