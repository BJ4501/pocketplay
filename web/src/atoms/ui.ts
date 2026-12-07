import { atom } from 'jotai'

export const sidebarOpenAtom = atom(false)
export const mobileMenuOpenAtom = atom(false)

export type ThemeMode = 'light' | 'dark'

const STORAGE_KEY = 'pp-theme'

function getInitialTheme(): ThemeMode {
  if (typeof window === 'undefined') return 'light'
  const saved = localStorage.getItem(STORAGE_KEY)
  if (saved === 'light' || saved === 'dark') return saved
  return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

function applyTheme(mode: ThemeMode) {
  if (typeof document === 'undefined') return
  document.documentElement.classList.toggle('dark', mode === 'dark')
}

const baseThemeAtom = atom<ThemeMode>(getInitialTheme())

// 读取/写入主题：写入时同步到 localStorage 并应用到 <html>
export const themeAtom = atom(
  (get) => get(baseThemeAtom),
  (get, set, next?: ThemeMode) => {
    const value = next ?? (get(baseThemeAtom) === 'dark' ? 'light' : 'dark')
    set(baseThemeAtom, value)
    if (typeof window !== 'undefined') {
      localStorage.setItem(STORAGE_KEY, value)
    }
    applyTheme(value)
  }
)

// 应用初始主题（在模块加载时执行一次，避免首屏闪烁）
applyTheme(getInitialTheme())
