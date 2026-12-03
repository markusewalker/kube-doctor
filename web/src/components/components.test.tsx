import { render, screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { cluster } from '@/test/fixtures'

import { Meter } from './Meter'
import { NodesTable } from './NodesTable'
import { StatTile } from './StatTile'
import { StatusIndicator, nodeTone } from './StatusIndicator'
import { runtimeLabel } from '@/lib/health'

describe('StatusIndicator', () => {
  it('always shows the state as text, with a decorative icon', () => {
    const { container } = render(<StatusIndicator tone="critical" label="Not ready" />)

    expect(screen.getByText('Not ready')).toBeInTheDocument()
    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
  })

  it('uses a different icon shape per tone, so color is never the only cue', () => {
    const shapes = (['good', 'warning', 'critical', 'neutral'] as const).map((tone) => {
      const { container, unmount } = render(<StatusIndicator tone={tone} label={tone} />)
      const html = container.querySelector('svg')?.innerHTML ?? ''
      unmount()
      return html
    })

    expect(new Set(shapes).size).toBe(4)
  })

  it('keeps the label in the text color, not the status color', () => {
    render(<StatusIndicator tone="critical" label="Failed" />)

    expect(screen.getByText('Failed').className).toContain('text-primary')
    expect(screen.getByText('Failed').className).not.toContain('text-critical')
  })
})

describe('nodeTone', () => {
  it('maps node statuses and treats anything else as neutral', () => {
    expect(nodeTone('Ready')).toBe('good')
    expect(nodeTone('NotReady')).toBe('critical')
    expect(nodeTone('Unknown')).toBe('warning')
    expect(nodeTone('Mystery')).toBe('neutral')
  })
})

describe('Meter', () => {
  it('exposes the ratio to assistive technology', () => {
    render(<Meter label="Nodes" value={2} total={3} noun="ready" />)

    const meter = screen.getByRole('meter', { name: 'Nodes' })
    expect(meter).toHaveAttribute('aria-valuenow', '2')
    expect(meter).toHaveAttribute('aria-valuemax', '3')
    expect(meter).toHaveAttribute('aria-valuetext', '2 of 3 ready')
  })

  it('says "All" when full and "None" when there is nothing to measure', () => {
    const { rerender } = render(<Meter label="Nodes" value={3} total={3} noun="ready" />)
    expect(screen.getByText('All ready')).toBeInTheDocument()

    rerender(<Meter label="Nodes" value={0} total={0} noun="ready" />)
    expect(screen.getByText('None')).toBeInTheDocument()
  })

  it('sizes the fill to the ratio and never beyond the track', () => {
    const { container, rerender } = render(<Meter label="Nodes" value={1} total={4} noun="ready" />)
    const fill = () => container.querySelector<HTMLElement>('[role="meter"] > div')!

    expect(fill().style.width).toBe('25%')

    rerender(<Meter label="Nodes" value={9} total={4} noun="ready" />)
    expect(fill().style.width).toBe('100%')

    rerender(<Meter label="Nodes" value={0} total={0} noun="ready" />)
    expect(fill().style.width).toBe('0%')
  })

  it('shows the severity in the fill and a lighter tint of it as the track', () => {
    const { container } = render(<Meter label="Nodes" value={1} total={4} noun="ready" />)
    const meter = container.querySelector('[role="meter"]')!

    expect(meter.firstElementChild!.className).toContain('bg-critical')
    expect(meter.className).toContain('--status-critical')
  })
})

describe('StatTile', () => {
  it('shows the value with thousands separators and no flag for zero', () => {
    render(<StatTile label="Pending" value={0} attention="warning" attentionLabel="Not scheduled yet" />)

    expect(screen.getByText('0')).toBeInTheDocument()
    expect(screen.queryByText('Not scheduled yet')).not.toBeInTheDocument()
  })

  it('flags a non-zero count with text, not just color', () => {
    render(<StatTile label="Failed" value={1234} attention="critical" attentionLabel="Failed" />)

    expect(screen.getByText('1,234')).toBeInTheDocument()
    expect(screen.getByText('Failed', { selector: 'span' })).toBeInTheDocument()
  })

  it('never flags a tile that has no attention level', () => {
    render(<StatTile label="Running" value={50} />)

    expect(screen.queryByText('Needs attention')).not.toBeInTheDocument()
  })
})

describe('NodesTable', () => {
  it('lists each node with readable status and runtime', () => {
    render(<NodesTable nodes={cluster().nodes} runtimeLabel={runtimeLabel} />)

    expect(screen.getByRole('heading', { name: 'Nodes (3)' })).toBeInTheDocument()

    const row = (name: string) => screen.getByRole('row', { name: new RegExp(name) })
    expect(within(row('cp-1')).getByText('Ready')).toBeInTheDocument()
    expect(within(row('cp-1')).getByText('control-plane, etcd')).toBeInTheDocument()
    expect(within(row('cp-1')).getByText('containerd 1.7.0')).toBeInTheDocument()
    expect(within(row('worker-1')).getByText('Not ready')).toBeInTheDocument()
    expect(within(row('worker-2')).getByText('Unknown')).toBeInTheDocument()
    expect(within(row('worker-2')).getByText('cri-o 1.28.0')).toBeInTheDocument()
  })

  it('has real table semantics', () => {
    render(<NodesTable nodes={cluster().nodes} runtimeLabel={runtimeLabel} />)

    expect(screen.getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Name', 'Status', 'Roles', 'OS', 'Runtime'])
    expect(screen.getByRole('rowheader', { name: 'cp-1' })).toBeInTheDocument()
  })

  it('says so when there are no nodes', () => {
    render(<NodesTable nodes={[]} runtimeLabel={runtimeLabel} />)

    expect(screen.getByText('No nodes reported.')).toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
  })
})