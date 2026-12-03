import { useClusterInfo, useHealth } from '@/api/queries'
import { ClusterSection } from '@/components/ClusterSection'
import { HealthSection } from '@/components/HealthSection'
import { useActiveContext } from '@/lib/useActiveContext'

/** Dashboard is a function that renders the landing page: overall health, readiness, pods, and the cluster's details. */
export function Dashboard() {
  const context = useActiveContext()
  const health = useHealth(context)
  const cluster = useClusterInfo(context)

  return (
    <main className="grid grid-cols-1 gap-4 lg:grid-cols-2 lg:items-start">
      <HealthSection query={health} />
      <ClusterSection query={cluster} />
    </main>
  )
}