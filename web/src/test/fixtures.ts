import type { ClusterInfo, HealthReport } from '@/api/types'

export function health(overrides: Partial<HealthReport> = {}): HealthReport {
  return {
    clusterName: 'my-context',
    crashLoopingPods: 0,
    failedPods: 0,
    healthyDeployments: 4,
    pendingPods: 0,
    readyNodes: 3,
    restartingPods: 0,
    runningPods: 20,
    status: 'Healthy',
    totalDeployments: 4,
    totalNodes: 3,
    totalPods: 26,
    unavailableDeployments: [],
    ...overrides,
  }
}

export function cluster(overrides: Partial<ClusterInfo> = {}): ClusterInfo {
  return {
    apiEndpoint: 'https://127.0.0.1:6443',
    cluster: 'my-cluster',
    context: 'my-context',
    distribution: { confidence: 'high', evidence: ['k3s signature'], name: 'K3s' },
    nodes: [
      { containerRuntime: 'containerd://1.7.0', name: 'cp-1', osImage: 'Ubuntu 26.04', roles: 'control-plane, etcd', status: 'Ready' },
      { containerRuntime: 'containerd://1.7.0', name: 'worker-1', osImage: 'Ubuntu 26.04', roles: 'worker', status: 'NotReady' },
      { containerRuntime: 'cri-o://1.28.0', name: 'worker-2', osImage: 'Ubuntu 26.04', roles: 'worker', status: 'Unknown' },
    ],
    notReadyNodes: 2,
    platform: 'linux/amd64',
    provider: { confidence: 'low', evidence: null, name: 'Self-managed / Unknown' },
    readyNodes: 1,
    totalNodes: 3,
    version: 'v1.36.5+k3s1',
    ...overrides,
  }
}

export function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
}

import type { ContextList } from '@/api/types'

/** contextList is a kubeconfig with two contexts, "beta" being the default. */
export function contextList(overrides: Partial<ContextList> = {}): ContextList {
  return {
    contexts: [
      { cluster: 'cluster-alpha', current: false, name: 'alpha', server: 'https://alpha.test:6443', user: 'u' },
      { cluster: 'cluster-beta', current: true, name: 'beta', server: 'https://beta.test:6443', user: 'u' },
    ],
    current: 'beta',
    warnings: [],
    ...overrides,
  }
}

import type { DiagnosticReport } from '@/api/types'

/**
 * report is a diagnosis with three findings: a critical deployment problem and a high crash loop,
 * each explained by a cause, and a low-severity finding that no cause explains.
 */
export function report(overrides: Partial<DiagnosticReport> = {}): DiagnosticReport {
  return {
    clusterName: 'beta',
    findings: [
      {
        description: '0 of 2 desired replicas are available.',
        evidence: ['desired=2 updated=0 ready=0 available=0'],
        id: 'deployment-unavailable:Deployment/shop/db',
        resource: { kind: 'Deployment', name: 'db', namespace: 'shop' },
        ruleId: 'deployment-unavailable',
        severity: 'critical',
        title: 'Deployment has unavailable replicas',
      },
      {
        description: '1 of 1 containers in the pod are repeatedly crashing.',
        evidence: ['container "app" is in CrashLoopBackOff with 6 restarts'],
        id: 'pod-crashloop:Pod/other/api',
        resource: { kind: 'Pod', name: 'api', namespace: 'other' },
        ruleId: 'pod-crashloop',
        severity: 'high',
        title: 'Pod is in CrashLoopBackOff',
      },
      {
        description: 'Containers crashed several times before recovering.',
        evidence: null,
        id: 'pod-restarts:Pod/shop/web-1',
        resource: { kind: 'Pod', name: 'web-1', namespace: 'shop' },
        ruleId: 'pod-restarts',
        severity: 'low',
        title: 'Pod containers restarted repeatedly',
      },
    ],
    rootCauses: [
      {
        confidence: 'high',
        confidenceReason: 'the container state and 3 pull-failure event(s) agree',
        evidence: ['pod shop/db-1 container "db" is waiting: ImagePullBackOff'],
        findingIds: ['deployment-unavailable:Deployment/shop/db'],
        id: 'ImagePullFailure:Pod/shop/db-1',
        kind: 'ImagePullFailure',
        reason: 'pull access denied, repository does not exist (image "db:typo")',
        remediations: [
          {
            commands: [{ display: 'kubectl describe pod db-1 -n shop', resource: 'pod', verb: 'describe' }],
            description: 'Confirm the image name, tag and registry are spelled correctly.',
            title: 'Check the image reference',
          },
          {
            commands: [{ display: 'kubectl get pod db-1 -n shop -o=yaml', resource: 'pod', verb: 'get' }],
            description: 'Confirm the pod references a valid imagePullSecret.',
            title: 'Verify registry access',
          },
        ],
        resource: { kind: 'Pod', name: 'db-1', namespace: 'shop' },
        summary: 'Pod shop/db-1 cannot pull its container image',
      },
      {
        confidence: 'low',
        confidenceReason: 'the container is crash looping but no termination details were reported',
        evidence: ['pod other/api container "app" is in CrashLoopBackOff with 6 restarts'],
        findingIds: ['pod-crashloop:Pod/other/api'],
        id: 'ApplicationCrash:Pod/other/api',
        kind: 'ApplicationCrash',
        reason: '',
        remediations: [{ description: 'Look at the application logs.', title: 'Read the logs' }],
        resource: { kind: 'Pod', name: 'api', namespace: 'other' },
        summary: 'Application in pod other/api keeps crashing',
      },
    ],
    summary: { critical: 1, high: 1, info: 0, low: 1, medium: 0, total: 3 },
    ...overrides,
  }
}

import type { Topology } from '@/api/types'

/**
 * topology is a small graph: a deployment with one crash-looping and one healthy pod, on two nodes.
 * Six resources, three of which need attention (the deployment, its replica set and the crashing pod).
 */
export function topology(overrides: Partial<Topology> = {}): Topology {
  return {
    clusterName: 'beta',
    edges: [
      { from: 'Deployment/shop/web', kind: 'owns', to: 'ReplicaSet/shop/web-rs' },
      { from: 'ReplicaSet/shop/web-rs', kind: 'owns', to: 'Pod/shop/web-1' },
      { from: 'ReplicaSet/shop/web-rs', kind: 'owns', to: 'Pod/shop/web-2' },
      { from: 'Pod/shop/web-1', kind: 'runsOn', to: 'Node/n1' },
      { from: 'Pod/shop/web-2', kind: 'runsOn', to: 'Node/n2' },
    ],
    nodes: [
      {
        detail: '1 of 3 available',
        findings: [{ id: 'deployment-unavailable:Deployment/shop/web', severity: 'critical', title: 'Deployment has unavailable replicas' }],
        id: 'Deployment/shop/web',
        kind: 'Deployment',
        name: 'web',
        namespace: 'shop',
        status: 'critical',
      },
      { detail: '1 of 3 available', findings: [], id: 'ReplicaSet/shop/web-rs', kind: 'ReplicaSet', name: 'web-rs', namespace: 'shop', status: 'warning' },
      {
        detail: 'CrashLoopBackOff',
        findings: [{ id: 'pod-crashloop:Pod/shop/web-1', severity: 'high', title: 'Pod is in CrashLoopBackOff' }],
        id: 'Pod/shop/web-1',
        kind: 'Pod',
        name: 'web-1',
        namespace: 'shop',
        status: 'critical',
      },
      { detail: 'Running', findings: [], id: 'Pod/shop/web-2', kind: 'Pod', name: 'web-2', namespace: 'shop', status: 'healthy' },
      { detail: 'Ready', findings: [], id: 'Node/n1', kind: 'Node', name: 'n1', status: 'healthy' },
      { detail: 'Ready', findings: [], id: 'Node/n2', kind: 'Node', name: 'n2', status: 'healthy' },
    ],
    omitted: 0,
    view: 'findings',
    ...overrides,
  }
}

import type { SavedReport, SavedReportSummary } from '@/api/types'

/** savedReportSummary is one row of the reports list. */
export function savedReportSummary(overrides: Partial<SavedReportSummary> = {}): SavedReportSummary {
  return {
    clusterName: 'beta',
    createdAt: '2026-12-02T10:00:00Z',
    findings: { critical: 1, high: 1, info: 0, low: 1, medium: 0, total: 3 },
    id: 'a'.repeat(32),
    rootCauses: 2,
    title: 'Before the upgrade',
    updatedAt: '2026-12-02T10:00:00Z',
    ...overrides,
  }
}

/** report is a saved report holding the standard three-finding report. */
export function savedReport(overrides: Partial<SavedReport> = {}): SavedReport {
  return {
    createdAt: '2026-12-02T10:00:00Z',
    id: 'a'.repeat(32),
    notes: 'Seen by on-call.\nWaiting on the registry team.',
    diagnosis: report(),
    title: 'Before the upgrade',
    updatedAt: '2026-12-02T10:00:00Z',
    ...overrides,
  }
}