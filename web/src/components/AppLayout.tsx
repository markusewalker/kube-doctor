import { useIsFetching, useQueryClient } from '@tanstack/react-query'
import { RefreshCw } from 'lucide-react'
import { useEffect } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router'

import { useContexts } from '@/api/queries'
import { resolveContext, searchWithContext, warningsFor } from '@/lib/context'
import type { LayoutContext } from '@/lib/useActiveContext'
import { useQueryInfo } from '@/lib/useQueryInfo'
import { useSelectedContext } from '@/lib/useSelectedContext'
import { cn } from '@/lib/utils'

import { ContextSwitcher } from './ContextSwitcher'
import { KubeconfigWarnings } from './KubeconfigWarnings'
import { Logo } from './Logo'
import { ThemeToggle } from './ThemeToggle'
import { Button } from './ui/button'

const tabs = [
  { to: '/', label: 'Dashboard', end: true },
  { to: '/findings', label: 'Findings', end: false },
  { to: '/topology', label: 'Topology', end: false },
  { to: '/reports', label: 'Reports', end: false },
  { to: '/clusters', label: 'Clusters', end: false },
]

/**
 * AppLayout is a function that renders the frame around every page: the logo, the context switcher, the tabs, refresh and
 * theme controls, and any kubeconfig warnings. It owns which context is shown and hands it to the
 * page, so switching context or tab keeps the selection.
 */
export function AppLayout() {
  const queryClient = useQueryClient()
  const contexts = useContexts()
  const [selected, select] = useSelectedContext()
  const { updatedAt, servedContext } = useQueryInfo()
  const refreshing = useIsFetching() > 0
  const { pathname } = useLocation()

  // A selection that is no longer in the kubeconfig falls back to the default, and the address is cleaned.
  const context = resolveContext(selected, contexts.data)
  useEffect(() => {
    if (selected !== null && context === null) select(null)
  }, [selected, context, select])

  const contextName = context ?? contexts.data?.current ?? servedContext
  const warnings = contexts.data && pathname !== '/clusters' ? warningsFor(contexts.data, contextName) : []
  const refresh = () => void queryClient.refetchQueries({ type: 'active' })

  const outletContext: LayoutContext = { context }

  return (
    <div className="mx-auto max-w-6xl px-4 py-6 sm:px-6">
      <header className="mb-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-3">
            <h1 aria-label="KubeDoctor">
              <Logo className="h-16 sm:h-20" />
            </h1>
            {contexts.data && contexts.data.contexts.length > 1 ? (
              <ContextSwitcher list={contexts.data} value={context} onChange={select} />
            ) : (
              contextName && (
                <span className="rounded-md border border-border bg-surface px-2 py-0.5 text-xs text-secondary" title="Kubernetes context">
                  {contextName}
                </span>
              )
            )}
          </div>

          <div className="flex items-center gap-2">
            {updatedAt > 0 && <span className="text-xs text-secondary">Updated {new Date(updatedAt).toLocaleTimeString()}</span>}
            <Button onClick={refresh} disabled={refreshing} aria-label="Refresh">
              <RefreshCw aria-hidden className={cn('size-4', refreshing && 'animate-spin motion-reduce:animate-none')} />
              Refresh
            </Button>
            <ThemeToggle />
          </div>
        </div>

        <nav aria-label="Main" className="mt-4 flex gap-1 overflow-x-auto border-b border-border">
          {tabs.map((tab) => (
            <NavLink
              key={tab.to}
              to={{ pathname: tab.to, search: searchWithContext('', selected) }}
              end={tab.end}
              className={({ isActive }) =>
                cn(
                  '-mb-px border-b-2 px-3 py-2 text-sm font-medium',
                  isActive ? 'border-accent text-primary' : 'border-transparent text-secondary hover:text-primary',
                )
              }
            >
              {tab.label}
            </NavLink>
          ))}
        </nav>
      </header>

      <KubeconfigWarnings warnings={warnings} />

      <Outlet context={outletContext} />
    </div>
  )
}