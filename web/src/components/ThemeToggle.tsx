import { Monitor, Moon, Sun } from 'lucide-react'
import { useState } from 'react'

import { applyPreference, getStoredPreference, nextPreference, type ThemePreference } from '@/lib/theme'

import { Button } from './ui/button'

const icons = { system: Monitor, light: Sun, dark: Moon } as const

// ThemeToggle is a function that cycles between following the system, light and dark.
export function ThemeToggle() {
  const [preference, setPreference] = useState<ThemePreference>(getStoredPreference)
  const Icon = icons[preference]
  const next = nextPreference(preference)

  return (
    <Button
      variant="ghost"
      size="icon"
      aria-label={`Theme: ${preference}. Switch to ${next}.`}
      title={`Theme: ${preference}`}
      onClick={() => {
        applyPreference(next)
        setPreference(next)
      }}
    >
      <Icon aria-hidden className="size-4" />
    </Button>
  )
}