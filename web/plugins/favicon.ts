import { readFileSync } from 'node:fs'

import type { Plugin } from 'vite'

const WORDMARK_MARKER = '<!-- Wordmark -->'
export const FAVICON_VIEWBOX = '30 17.5 180 180'

/** markFromLogo returns a standalone SVG of the logo's mark: everything before the wordmark. */
export function markFromLogo(logo: string): string {
  const end = logo.indexOf(WORDMARK_MARKER)
  if (end === -1) {
    throw new Error(`logo.svg has no "${WORDMARK_MARKER}" marker, so its mark cannot be separated from the wordmark`)
  }

  const mark = logo
    .slice(0, end)
    .replace(/\s*<title\b[\s\S]*?<\/title>/, '')
    .replace(/\s*<desc\b[\s\S]*?<\/desc>/, '')
    .replace(/\s*<linearGradient id="w"[\s\S]*?<\/linearGradient>/, '')
    .replace(
      /<svg\b[^>]*>/,
      `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${FAVICON_VIEWBOX}" width="64" height="64">\n  <title>KubeDoctor</title>`,
    )

  return `${mark.trimEnd()}\n</svg>\n`
}

/** faviconFromLogo serves and emits /favicon.svg, generated from the logo at logoPath. */
export function faviconFromLogo(logoPath: string): Plugin {
  // Read on every use so edits to the logo show up on reload in dev.
  const generate = () => markFromLogo(readFileSync(logoPath, 'utf8'))

  return {
    name: 'kubedoctor-favicon-from-logo',

    buildStart() {
      this.addWatchFile(logoPath)
    },

    configureServer(server) {
      server.middlewares.use('/favicon.svg', (_req, res) => {
        res.setHeader('Content-Type', 'image/svg+xml')
        res.end(generate())
      })
    },

    generateBundle() {
      this.emitFile({ type: 'asset', fileName: 'favicon.svg', source: generate() })
    },
  }
}