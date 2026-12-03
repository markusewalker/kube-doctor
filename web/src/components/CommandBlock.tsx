import { Check, Copy } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { Button } from './ui/button'

type CopyState = 'idle' | 'copied' | 'failed'

// CommandBlock is a function that shows a command exactly as the server rendered it, with a button to copy it.
export function CommandBlock({ command }: { command: string }) {
  const [state, setState] = useState<CopyState>('idle')
  const timer = useRef<number | undefined>(undefined)

  useEffect(() => () => window.clearTimeout(timer.current), [])

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command)
      setState('copied')
    } catch {
      setState('failed')
    }

    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setState('idle'), 2000)
  }

  return (
    <div className="flex items-center gap-2 rounded-md border border-border bg-page px-3 py-2">
      <code className="min-w-0 flex-1 break-words font-mono text-xs text-primary">{command}</code>
      <span role="status" className="text-xs text-secondary">
        {state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : ''}
      </span>
      <Button variant="ghost" size="icon" className="size-7 shrink-0" aria-label={`Copy command: ${command}`} onClick={() => void copy()}>
        {state === 'copied' ? <Check aria-hidden className="size-4 text-good" /> : <Copy aria-hidden className="size-4" />}
      </Button>
    </div>
  )
}