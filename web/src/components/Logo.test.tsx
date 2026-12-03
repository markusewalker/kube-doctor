import { readFileSync } from 'node:fs'
import path from 'node:path'

import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { Logo } from './Logo'

const logoFile = path.resolve(import.meta.dirname, '../assets/logo.svg')

describe('Logo', () => {
  it('shows the logo with its wordmark and tagline, named for assistive technology', () => {
    render(<Logo />)

    // Named from the logo's <title> and <desc>: the product name, then what the picture shows.
    expect(screen.getByRole('img', { name: /^KubeDoctor\b.*stethoscope/ })).toBeInTheDocument()
    expect(screen.getByText('KubeDoctor', { selector: 'text' })).toBeInTheDocument()
    expect(screen.getByText('Diagnose. Explain. Fix.')).toBeInTheDocument()
  })

  it('is the actual logo file, not a copy', () => {
    const { container } = render(<Logo />)
    const asset = readFileSync(logoFile, 'utf8')

    // Same shapes in the same order: compare the drawing instructions.
    const shapes = (svg: string) => [...svg.matchAll(/\b(?:d|points)="([^"]+)"/g)].map((m) => m[1]!.replace(/\s+/g, ' '))

    expect(shapes(container.innerHTML)).toEqual(shapes(asset))
    expect(shapes(asset).length).toBeGreaterThanOrEqual(4)
  })

  it('takes its size from the class it is given', () => {
    const { container } = render(<Logo className="h-16" />)

    expect(container.firstElementChild).toHaveClass('logo', 'h-16')
  })
})

// CSS is not applied in these tests, so guard the one rule that keeps the logo visible on the dark
// theme: its earpieces are dark slate and would disappear against a dark background.
describe('logo theming', () => {
  const css = readFileSync(path.resolve(import.meta.dirname, '../index.css'), 'utf8')

  it('recolors only the earpieces and the tagline, and only through theme variables', () => {
    expect(css).toMatch(/\.logo svg \[fill="#1E293B"\]\s*{\s*fill: var\(--logo-ink\);\s*}/)
    expect(css).toMatch(/\.logo svg \[fill="#64748B"\]\s*{\s*fill: var\(--logo-tagline\);\s*}/)

    // No other logo fill (the gradients, the white wheel, the amber node) is overridden.
    const overrides = [...css.matchAll(/\.logo svg \[fill="([^"]+)"\]/g)].map((m) => m[1])
    expect(overrides).toEqual(['#1E293B', '#64748B'])
  })

  it('defines a lighter ink for the dark theme, and for dark OS settings before the theme is set', () => {
    expect(css).toMatch(/:root\[data-theme="dark"\]\s*{\s*--logo-ink: #cbd5e1;\s*--logo-tagline: #94a3b8;/)
    expect(css).toMatch(/:root:not\(\[data-theme\]\)\s*{\s*--logo-ink: #cbd5e1;\s*--logo-tagline: #94a3b8;/)
    // Light theme keeps the logo's own colors.
    expect(css).toMatch(/:root\s*{\s*--logo-ink: #1e293b;\s*--logo-tagline: #64748b;/)
  })

  it('overrides fills that really are in the logo, with its own light-theme colors', () => {
    const asset = readFileSync(logoFile, 'utf8')

    expect(asset).toContain('fill="#1E293B"') // earpieces
    expect(asset).toContain('fill="#64748B"') // tagline
  })
})