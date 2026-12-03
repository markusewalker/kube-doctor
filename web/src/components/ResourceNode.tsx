import { Handle, Position, type Node, type NodeProps } from '@xyflow/react'

import type { TopologyNode } from '@/api/types'
import { statusLabels, statusTone } from '@/lib/topology'
import { cn } from '@/lib/utils'

import { StatusIndicator } from './StatusIndicator'
import { Badge } from './ui/badge'

export type ResourceFlowNode = Node<{ resource: TopologyNode }, 'resource'>

/** ResourceNode is a function that renders one resource in the graph: its kind, name, health and how many 
 * findings concern it. */
export function ResourceNode({ data, selected }: NodeProps<ResourceFlowNode>) {
  const { resource } = data
  const placeholder = resource.kind === 'More'

  return (
    <>
      <Handle type="target" position={Position.Left} isConnectable={false} className="!size-1 !border-0 !bg-transparent" />
      <div
        className={cn(
          'w-60 rounded-lg border bg-surface px-3 py-2 text-left',
          placeholder && 'border-dashed',
          selected ? 'border-accent ring-2 ring-accent' : 'border-border',
        )}
      >
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs text-secondary">{placeholder ? 'Not shown' : resource.kind}</span>
          {resource.findings.length > 0 && (
            <Badge>{resource.findings.length === 1 ? '1 finding' : `${resource.findings.length} findings`}</Badge>
          )}
        </div>
        <div className="truncate text-sm font-medium text-primary" title={resource.name}>
          {resource.name}
        </div>
        {!placeholder && <StatusIndicator tone={statusTone(resource.status)} label={resource.detail ?? statusLabels[resource.status]} className="mt-1 text-xs" />}
      </div>
      <Handle type="source" position={Position.Right} isConnectable={false} className="!size-1 !border-0 !bg-transparent" />
    </>
  )
}