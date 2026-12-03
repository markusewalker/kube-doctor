import type { HealthReport } from '@/api/types'

import { plural } from './utils'

/** degradedReasons is a function that lists, in plain words, why a report is not healthy. */
export function degradedReasons(report: HealthReport): string[] {
  const reasons: string[] = []

  const notReady = report.totalNodes - report.readyNodes
  if (notReady > 0) reasons.push(`${plural(notReady, 'node')} not ready`)

  if (report.pendingPods > 0) reasons.push(`${plural(report.pendingPods, 'pending pod')}`)
  if (report.failedPods > 0) reasons.push(`${plural(report.failedPods, 'failed pod')}`)
  if (report.crashLoopingPods > 0) reasons.push(`${plural(report.crashLoopingPods, 'crash-looping pod')}`)

  const unavailable = report.totalDeployments - report.healthyDeployments
  if (unavailable > 0) reasons.push(`${plural(unavailable, 'deployment')} unavailable`)

  return reasons
}

export type MeterState = 'none' | 'ok' | 'warning' | 'critical'

/** meterState is a function that decides the severity of a "value of total" ratio. */
export function meterState(value: number, total: number): MeterState {
  if (total <= 0) return 'none'
  if (value >= total) return 'ok'
  if (value <= 0 || value / total < 0.5) return 'critical'

  return 'warning'
}

/** runtimeLabel is a function that turns "containerd://1.7.0" into "containerd 1.7.0". */
export function runtimeLabel(runtime: string): string {
  const [name, version] = runtime.split('://')

  return version ? `${name} ${version}` : runtime
}