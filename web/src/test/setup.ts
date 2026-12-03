import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: (query: string) => ({
    matches: false,
    media: query,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    onchange: null,
    dispatchEvent: () => false,
  }),
})

// jsdom has no layout engine; the graph library measures elements, so give it plausible answers.
class ResizeObserverStub {
  constructor(private readonly callback: ResizeObserverCallback) {}
  observe(target: Element) {
    this.callback([{ target } as ResizeObserverEntry], this as unknown as ResizeObserver)
  }
  unobserve() {}
  disconnect() {}
}

class DOMMatrixReadOnlyStub {
  m22 = 1
}

Object.defineProperty(window, 'ResizeObserver', { writable: true, value: ResizeObserverStub })
Object.defineProperty(window, 'DOMMatrixReadOnly', { writable: true, value: DOMMatrixReadOnlyStub })
Object.defineProperties(HTMLElement.prototype, {
  offsetHeight: { get: () => 100, configurable: true },
  offsetWidth: { get: () => 240, configurable: true },
})
SVGGraphicsElement.prototype.getBBox = () => ({ x: 0, y: 0, width: 0, height: 0 }) as DOMRect

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  localStorage.clear()
  delete document.documentElement.dataset.theme
  window.history.replaceState(null, '', '/')
})