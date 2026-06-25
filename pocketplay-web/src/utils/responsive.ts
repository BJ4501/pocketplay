export const breakpoints = {
  sm: 640,
  md: 768,
  lg: 1024,
  xl: 1280,
} as const

export function isMobile(): boolean {
  if (typeof window === 'undefined') return false
  return window.innerWidth < breakpoints.md
}

export function isTablet(): boolean {
  if (typeof window === 'undefined') return false
  return window.innerWidth >= breakpoints.md && window.innerWidth < breakpoints.lg
}

export function isDesktop(): boolean {
  if (typeof window === 'undefined') return false
  return window.innerWidth >= breakpoints.lg
}

export function getGridColumns(): number {
  const w = window.innerWidth
  if (w >= breakpoints.xl) return 4
  if (w >= breakpoints.lg) return 3
  if (w >= breakpoints.md) return 2
  return 1
}
