export interface Identification {
  confidence: string
  evidence: string[] | null
  name: string
}

export interface NodeMetadata {
  containerRuntime: string
  name: string
  osImage: string
  roles: string
  status: string
}

export interface ClusterInfo {
  apiEndpoint: string
  cluster: string
  context: string
  distribution: Identification
  nodes: NodeMetadata[]
  notReadyNodes: number
  platform: string
  provider: Identification
  readyNodes: number
  totalNodes: number
  version: string
}

export interface UnavailableDeployment {
  availableReplicas: number
  desiredReplicas: number
  name: string
  namespace: string
}

export interface HealthReport {
  clusterName: string
  crashLoopingPods: number
  failedPods: number
  healthyDeployments: number
  pendingPods: number
  readyNodes: number
  restartingPods: number
  runningPods: number
  status: string
  totalDeployments: number
  totalNodes: number
  totalPods: number
  unavailableDeployments: UnavailableDeployment[]
}

export interface ContextInfo {
  cluster: string
  current: boolean
  name: string
  namespace?: string
  server: string
  user: string
}

export interface ContextWarning {
  contexts: string[]
  message: string
}

export interface ContextList {
  contexts: ContextInfo[]
  current: string
  warnings: ContextWarning[]
}

export type Severity = 'critical' | 'high' | 'medium' | 'low' | 'info'

export interface ObjectRef {
  kind: string
  name: string
  namespace?: string
}

export interface Finding {
  description: string
  evidence: string[] | null
  id: string
  resource: ObjectRef
  ruleId: string
  severity: Severity
  title: string
}

export interface Command {
  display: string
  flags?: string[]
  name?: string
  namespace?: string
  resource: string
  verb: string
}

export interface Remediation {
  commands?: Command[]
  description: string
  title: string
}

export interface RootCause {
  confidence: 'high' | 'medium' | 'low'
  confidenceReason: string
  evidence: string[] | null
  findingIds: string[]
  id: string
  kind: string
  reason: string
  remediations: Remediation[]
  resource: ObjectRef
  summary: string
}

export interface FindingSummary {
  critical: number
  high: number
  info: number
  low: number
  medium: number
  total: number
}

export interface DiagnosticReport {
  clusterName: string
  findings: Finding[]
  namespace?: string
  rootCauses: RootCause[]
  summary: FindingSummary
}

export type TopologyStatus = 'healthy' | 'warning' | 'critical' | 'idle' | 'unknown'

export interface TopologyFinding {
  id: string
  severity: Severity
  title: string
}

export interface TopologyNode {
  detail?: string
  findings: TopologyFinding[]
  id: string
  kind: string
  name: string
  namespace?: string
  status: TopologyStatus
}

export interface TopologyEdge {
  from: string
  kind: 'owns' | 'runsOn'
  to: string
}

export interface Topology {
  clusterName: string
  edges: TopologyEdge[]
  namespace?: string
  nodes: TopologyNode[]
  omitted: number
  view: 'findings' | 'all'
}

export interface SavedReportSummary {
  clusterName: string
  createdAt: string
  findings: FindingSummary
  id: string
  namespace?: string
  rootCauses: number
  title: string
  updatedAt: string
}

export interface SavedReport {
  createdAt: string
  id: string
  notes: string
  diagnosis: DiagnosticReport
  title: string
  updatedAt: string
}