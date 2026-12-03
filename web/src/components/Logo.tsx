import logoSvg from '@/assets/logo.svg?raw'

import { cn } from '@/lib/utils'

export function Logo({ className }: { className?: string }) {
  return <span className={cn('logo inline-flex', className)} dangerouslySetInnerHTML={{ __html: logoSvg }} />
}