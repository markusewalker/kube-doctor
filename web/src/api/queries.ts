import { queryOptions, useMutation, useQueries, useQuery, useQueryClient } from '@tanstack/react-query'

import { getJSON, sendJSON } from './client'
import { withParams } from './path'
import type { ClusterInfo, ContextList, DiagnosticReport, HealthReport, SavedReport, SavedReportSummary, Severity, Topology } from './types'

// useHealth is a function that fetches the health report for a given context.
export function useHealth(context: string | null) {
  return useQuery({
    queryKey: ['health', context],
    queryFn: ({ signal }) => getJSON<HealthReport>(withParams('/api/v1/health', { context }), signal),
  })
}

const clusterQuery = (context: string | null) =>
  queryOptions({
    queryKey: ['cluster', context],
    queryFn: ({ signal }) => getJSON<ClusterInfo>(withParams('/api/v1/cluster', { context }), signal),
  })

export function useClusterInfo(context: string | null) {
  return useQuery(clusterQuery(context))
}

export function useClusterChecks(contexts: string[], requested: ReadonlySet<string>) {
  return useQueries({ queries: contexts.map((name) => ({ ...clusterQuery(name), enabled: requested.has(name), retry: false })) })
}

export interface DiagnoseFilters {
  namespace: string | null
  minSeverity: Severity
}

// useDiagnose is a function that fetches a diagnostic report for a given context and filters.
export function useDiagnose(context: string | null, { namespace, minSeverity }: DiagnoseFilters) {
  return useQuery({
    queryKey: ['diagnose', context, namespace, minSeverity],
    queryFn: ({ signal }) =>
      getJSON<DiagnosticReport>(
        withParams('/api/v1/diagnose', { context, namespace, minSeverity: minSeverity === 'info' ? null : minSeverity }),
        signal,
      ),
  })
}

export interface TopologyFilters {
  namespace: string | null
  view: 'findings' | 'all'
}

// useTopology is a function that fetches the cluster topology for a given context and filters.
export function useTopology(context: string | null, { namespace, view }: TopologyFilters) {
  return useQuery({
    queryKey: ['topology', context, namespace, view],
    queryFn: ({ signal }) =>
      getJSON<Topology>(
        withParams('/api/v1/topology', { context, namespace, view: view === 'findings' ? null : view }),
        signal,
      ),
  })
}

// useContexts is a function that fetches the list of available contexts.
export function useContexts() {
  return useQuery({
    queryKey: ['contexts'],
    queryFn: ({ signal }) => getJSON<ContextList>('/api/v1/contexts', signal),
  })
}

const reportsPath = '/api/v1/reports'

// useReports is a function that fetches the saved reports, newest first.
export function useReports() {
  return useQuery({
    queryKey: ['reports'],
    queryFn: ({ signal }) => getJSON<SavedReportSummary[]>(reportsPath, signal),
  })
}

// useReport is a function that fetches one saved report, with its report.
export function useReport(id: string | null) {
  return useQuery({
    queryKey: ['report', id],
    queryFn: ({ signal }) => getJSON<SavedReport>(`${reportsPath}/${encodeURIComponent(id ?? '')}`, signal),
    enabled: id !== null,
  })
}

export interface NewReport {
  context: string | null
  namespace: string | null
  notes: string
  title: string
}

// useSaveReport is a function that asks the server to diagnose a cluster and save the result.
export function useSaveReport() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ context, namespace, notes, title }: NewReport) =>
      sendJSON<SavedReport>('POST', reportsPath, {
        ...(context ? { context } : {}),
        ...(namespace ? { namespace } : {}),
        notes,
        title,
      }),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['reports'] }),
  })
}

// useUpdateReport is a function that changes the title or notes of a saved report.
export function useUpdateReport(id: string) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (change: { notes?: string; title?: string }) => sendJSON<SavedReport>('PATCH', `${reportsPath}/${encodeURIComponent(id)}`, change),
    onSuccess: (updated) => {
      queryClient.setQueryData(['report', id], updated)

      return queryClient.invalidateQueries({ queryKey: ['reports'] })
    },
  })
}

// useDeleteReport is a function that deletes a saved report.
export function useDeleteReport(id: string) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: () => sendJSON<void>('DELETE', `${reportsPath}/${encodeURIComponent(id)}`),
    onSuccess: () => {
      queryClient.removeQueries({ queryKey: ['report', id] })

      return queryClient.invalidateQueries({ queryKey: ['reports'] })
    },
  })
}

// useDeleteReports is a function that deletes several saved reports.
export function useDeleteReports() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: async (ids: string[]) => {
      const results = await Promise.allSettled(ids.map((id) => sendJSON<void>('DELETE', `${reportsPath}/${encodeURIComponent(id)}`)))
      const failed = ids.filter((_, index) => results[index]?.status === 'rejected')

      return { deleted: ids.filter((id) => !failed.includes(id)), failed }
    },
    onSettled: (_data, _error, ids) => {
      ids.forEach((id) => queryClient.removeQueries({ queryKey: ['report', id] }))

      return queryClient.invalidateQueries({ queryKey: ['reports'] })
    },
  })
}