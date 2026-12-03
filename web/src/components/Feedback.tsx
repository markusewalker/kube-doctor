import { XCircle } from 'lucide-react'

import { ApiError } from '@/api/client'
import { cn } from '@/lib/utils'

import { Button } from './ui/button'

// Skeleton is a function that renders a placeholder block shown while data loads.
export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cn('animate-pulse rounded-md bg-border motion-reduce:animate-none', className)} />
}

// LoadingStatus is a function that announces loading to screen readers; the visual placeholders are Skeletons.
export function LoadingStatus({ children }: { children: string }) {
  return (
    <p role="status" className="sr-only">
      {children}
    </p>
  )
}

// ErrorNotice is a function that explains a failed request and offers a retry.
export function ErrorNotice({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  const message = error instanceof ApiError || error instanceof Error ? error.message : 'Something went wrong.'

  return (
    <div role="alert" className="flex items-start gap-3 rounded-lg border border-border p-4">
      <XCircle aria-hidden className="mt-0.5 size-5 shrink-0 text-critical" />
      <div className="min-w-0 flex-1">
        <p className="text-sm font-medium text-primary">Could not load this section</p>
        <p className="mt-1 break-words text-sm text-secondary">{message}</p>
      </div>
      <Button onClick={onRetry}>Retry</Button>
    </div>
  )
}