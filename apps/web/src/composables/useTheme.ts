import { ref, watchEffect } from 'vue'

export type ThemeMode = 'dark' | 'light'

const THEME_KEY = 'douyu_danmu_theme'

function getInitialTheme(): ThemeMode {
  try {
    const saved = localStorage.getItem(THEME_KEY)
    if (saved === 'light' || saved === 'dark') {
      return saved
    }
    if (window.matchMedia?.('(prefers-color-scheme: light)').matches) {
      return 'light'
    }
  } catch {
    // ignore storage access errors
  }
  return 'dark'
}

const theme = ref<ThemeMode>(getInitialTheme())

watchEffect(() => {
  document.documentElement.setAttribute('data-theme', theme.value)
  try {
    localStorage.setItem(THEME_KEY, theme.value)
  } catch {
    // ignore storage access errors
  }
})

export function useTheme() {
  function toggleTheme() {
    theme.value = theme.value === 'dark' ? 'light' : 'dark'
  }

  return {
    theme,
    toggleTheme,
  }
}
