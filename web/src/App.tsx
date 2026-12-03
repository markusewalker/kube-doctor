import { Route, Routes } from 'react-router'

import { AppLayout } from '@/components/AppLayout'
import { Clusters } from '@/pages/Clusters'
import { Dashboard } from '@/pages/Dashboard'
import { Findings } from '@/pages/Findings'
import { ReportCompare } from '@/pages/ReportCompare'
import { ReportDetail } from '@/pages/ReportDetail'
import { Reports } from '@/pages/Reports'
import { NotFound } from '@/pages/NotFound'
import { Topology } from '@/pages/Topology'

export default function App() {
  return (
    <Routes>
      <Route element={<AppLayout />}>
        <Route index element={<Dashboard />} />
        <Route path="findings" element={<Findings />} />
        <Route path="topology" element={<Topology />} />
        <Route path="reports" element={<Reports />} />
        <Route path="reports/compare" element={<ReportCompare />} />
        <Route path="reports/:id" element={<ReportDetail />} />
        <Route path="clusters" element={<Clusters />} />
        <Route path="*" element={<NotFound />} />
      </Route>
    </Routes>
  )
}