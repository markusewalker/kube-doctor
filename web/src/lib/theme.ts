export type ThemePreference = 'light' | 'dark' | 'system'

const KEY = 'kubedoctor-theme'

const preferences: ThemePreference[] = ['system', 'light', 'dark']

/** nextPreference is a function that cycles system -> light -> dark -> system. */
export function nextPreference(current: ThemePreference): ThemePreference {
  return preferences[(preferences.indexOf(current) + 1) % preferences.length] ?? 'system'
}

/** getStoredPreference is a function that reads the saved choice; anything unrecognised, or unreadable storage, is "system". */
export function getStoredPreference(): ThemePreference {
  try {
    const value = localStorage.getItem(KEY)

    return value === 'light' || value === 'dark' ? value : 'system'
  } catch {
    return 'system'
  }
}

/** resolveTheme is a function that turns a preference into the theme to draw. */
export function resolveTheme(preference: ThemePreference, systemPrefersDark: boolean): 'light' | 'dark' {
  if (preference === 'system') return systemPrefersDark ? 'dark' : 'light'

  return preference
}

/** applyPreference is a function that saves the choice and sets the theme on the document. */
export function applyPreference(preference: ThemePreference): void {
  try {
    if (preference === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, preference)
  } catch {
    /* storage can be blocked; the choice then only lasts for this page */
  }

  const dark = matchMedia('(prefers-color-scheme: dark)').matches
  document.documentElement.dataset.theme = resolveTheme(preference, dark)
}