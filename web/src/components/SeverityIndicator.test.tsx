import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { severities } from '@/lib/severity'

import { SeverityIndicator } from './SeverityIndicator'

describe('SeverityIndicator', () => {
  it('shows each severity as text', () => {
    for (const [severity, label] of [['critical', 'Critical'], ['high', 'High'], ['medium', 'Medium'], ['low', 'Low'], ['info', 'Info']] as const) {
      const { unmount } = render(<SeverityIndicator severity={severity} />)
      expect(screen.getByText(label)).toBeInTheDocument()
      unmount()
    }
  })

  it('uses a different icon shape per severity, so the level never depends on color alone', () => {
    const shapes = severities.map((severity) => {
      const { container, unmount } = render(<SeverityIndicator severity={severity} />)
      const html = container.querySelector('svg')?.innerHTML ?? ''
      unmount()

      return html
    })

    expect(new Set(shapes).size).toBe(severities.length)
  })

  it('keeps the icon decorative and the label in the normal text color', () => {
    const { container } = render(<SeverityIndicator severity="critical" />)

    expect(container.querySelector('svg')).toHaveAttribute('aria-hidden', 'true')
    expect(screen.getByText('Critical').className).toContain('text-primary')
    expect(screen.getByText('Critical').className).not.toContain('text-critical')
  })

  it('takes a custom label, such as a count', () => {
    render(<SeverityIndicator severity="high" label="3 high" />)

    expect(screen.getByText('3 high')).toBeInTheDocument()
    expect(screen.queryByText('High')).not.toBeInTheDocument()
  })

  it('colors high with the serious status color, distinct from critical', () => {
    const color = (severity: 'critical' | 'high') => {
      const { container, unmount } = render(<SeverityIndicator severity={severity} />)
      const cls = container.querySelector('svg')!.getAttribute('class') ?? ''
      unmount()

      return cls
    }

    expect(color('critical')).toContain('text-critical')
    expect(color('high')).toContain('text-serious')
  })
})