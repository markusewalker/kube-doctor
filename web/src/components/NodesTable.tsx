import type { NodeMetadata } from '@/api/types'

import { StatusIndicator, nodeTone } from './StatusIndicator'
import { Card, CardContent, CardHeader, CardTitle } from './ui/card'

const statusLabels: Record<string, string> = { Ready: 'Ready', NotReady: 'Not ready', Unknown: 'Unknown' }

/** NodesTable is a function that lists the cluster's nodes with their status, roles and runtime. */
export function NodesTable({
  nodes,
  runtimeLabel,
  className,
}: {
  nodes: NodeMetadata[]
  runtimeLabel: (runtime: string) => string
  className?: string
}) {
  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>Nodes ({nodes.length})</CardTitle>
      </CardHeader>
      <CardContent className="pt-2">
        {nodes.length === 0 ? (
          <p className="py-6 text-center text-sm text-secondary">No nodes reported.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[36rem] border-collapse text-left text-sm">
              <thead>
                <tr className="border-b border-border text-xs text-secondary">
                  <th scope="col" className="py-2 pr-4 font-medium">Name</th>
                  <th scope="col" className="py-2 pr-4 font-medium">Status</th>
                  <th scope="col" className="py-2 pr-4 font-medium">Roles</th>
                  <th scope="col" className="py-2 pr-4 font-medium">OS</th>
                  <th scope="col" className="py-2 font-medium">Runtime</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {nodes.map((node) => (
                  <tr key={node.name}>
                    <th scope="row" className="py-2.5 pr-4 font-medium text-primary">{node.name}</th>
                    <td className="py-2.5 pr-4">
                      <StatusIndicator tone={nodeTone(node.status)} label={statusLabels[node.status] ?? node.status} />
                    </td>
                    <td className="py-2.5 pr-4 text-primary">{node.roles}</td>
                    <td className="py-2.5 pr-4 text-secondary">{node.osImage}</td>
                    <td className="py-2.5 text-secondary">{runtimeLabel(node.containerRuntime)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </CardContent>
    </Card>
  )
}