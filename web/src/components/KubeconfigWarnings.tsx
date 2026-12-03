import { AlertTriangle } from 'lucide-react'

import type { ContextWarning } from '@/api/types'

/** KubeconfigWarnings is a function that explains kubeconfig problems that affect the selected context. */
export function KubeconfigWarnings({ warnings }: { warnings: ContextWarning[] }) {
  if (warnings.length === 0) return null

  return (
    <aside aria-label="Kubeconfig warnings" className="mb-4 flex items-start gap-3 rounded-xl border border-border bg-surface p-4">
      <AlertTriangle aria-hidden className="mt-0.5 size-5 shrink-0 text-warning" />
      <div className="min-w-0 space-y-2">
        <p className="text-sm font-semibold text-primary">Check your kubeconfig</p>
        {warnings.map((warning) => (
          <p key={warning.message} className="break-words text-sm text-secondary">
            {warning.message}
          </p>
        ))}
      </div>
    </aside>
  )
}