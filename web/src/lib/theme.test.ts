import { describe, expect, it, vi } from 'vitest'

import { applyPreference, getStoredPreference, nextPreference, resolveTheme } from './theme'

describe('theme', () => {
  it('cycles system -> light -> dark -> system', () => {
    expect(nextPreference('system')).toBe('light')
    expect(nextPreference('light')).toBe('dark')
    expect(nextPreference('dark')).toBe('system')
  })

  it('resolves "system" from the OS and respects an explicit choice', () => {
    expect(resolveTheme('system', true)).toBe('dark')
    expect(resolveTheme('system', false)).toBe('light')
    expect(resolveTheme('light', true)).toBe('light')
    expect(resolveTheme('dark', false)).toBe('dark')
  })

  it('reads only valid stored values', () => {
    expect(getStoredPreference()).toBe('system')
    localStorage.setItem('kubedoctor-theme', 'dark')
    expect(getStoredPreference()).toBe('dark')
    localStorage.setItem('kubedoctor-theme', 'neon')
    expect(getStoredPreference()).toBe('system')
  })

  it('saves an explicit choice and sets it on the document', () => {
    applyPreference('dark')
    expect(localStorage.getItem('kubedoctor-theme')).toBe('dark')
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('forgets the choice when going back to "system"', () => {
    applyPreference('dark')
    applyPreference('system')
    expect(localStorage.getItem('kubedoctor-theme')).toBeNull()
    expect(document.documentElement.dataset.theme).toBe('light') // the stubbed OS is light
  })

  it('still applies the theme when storage is blocked', () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked')
    })
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked')
    })

    expect(getStoredPreference()).toBe('system')
    expect(() => applyPreference('dark')).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('dark')

    vi.restoreAllMocks()
  })
})