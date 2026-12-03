import { Link } from 'react-router'

import { useSelectedContext } from '@/lib/useSelectedContext'
import { searchWithContext } from '@/lib/context'

// NotFound is a function that renders the page shown for an address that matches no page.
export function NotFound() {
  const [selected] = useSelectedContext()

  return (
    <main className="py-16 text-center">
      <h2 className="text-lg font-semibold text-primary">Page not found</h2>
      <p className="mt-2 text-sm text-secondary">There is nothing at this address.</p>
      <Link to={{ pathname: '/', search: searchWithContext('', selected) }} className="mt-4 inline-block text-sm text-accent underline underline-offset-2">
        Back to the dashboard
      </Link>
    </main>
  )
}