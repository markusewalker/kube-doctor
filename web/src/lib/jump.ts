import type { MouseEvent } from 'react'

// jumpTo is a function that scrolls to the element with the given ID and briefly highlights it. Plain
// hash links do not scroll reliably under the router.
export function jumpTo(event: MouseEvent, id: string) {
  const target = document.getElementById(id)
  if (!target) return

  event.preventDefault()
  target.scrollIntoView({ behavior: 'smooth', block: 'start' })
  target.classList.add('ring-2', 'ring-accent', 'rounded-lg')
  window.setTimeout(() => target.classList.remove('ring-2', 'ring-accent', 'rounded-lg'), 1500)
}
