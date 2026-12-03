import path from 'node:path'

import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

import { faviconFromLogo } from './plugins/favicon.ts'

const api = 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [react(), tailwindcss(), faviconFromLogo(path.resolve(import.meta.dirname, 'src/assets/logo.svg'))],
  resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } },
  build: {
    outDir: '../internal/webui/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: { '/api': api, '/healthz': api },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
  },
})