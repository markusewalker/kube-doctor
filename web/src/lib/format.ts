import type { ObjectRef } from '@/api/types'

/** formatRef is a function that renders a resource as "Kind namespace/name", or "Kind name" when it has no namespace. */
export function formatRef(ref: ObjectRef): string {
  return ref.namespace ? `${ref.kind} ${ref.namespace}/${ref.name}` : `${ref.kind} ${ref.name}`
}

/** formatTime is a function that renders an ISO timestamp in the reader's own locale and time zone. */
export function formatTime(iso: string): string {
  const time = new Date(iso)

  return Number.isNaN(time.getTime()) ? iso : time.toLocaleString()
}